package router

// Este paquete concentra la tabla de rutas HTTP y sus políticas de acceso.
// Los handlers implementan operaciones; aquí se decide qué middleware se
// ejecuta antes de cada operación (BD, JWT, rol, límites y enmascaramiento).

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/handler"
	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/middleware"
	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/token"
	ws "github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/websocket"
)

// Setup configura y retorna el router Gin con todas las rutas registradas.
func Setup(
	corsOrigins []string,
	jwtSecret string,
	pool *pgxpool.Pool,
	revStore token.RevocationStore,
	authH *handler.AuthHandler,
	companyH *handler.CompanyHandler,
	userH *handler.UserHandler,
	busH *handler.BusHandler,
	routeH *handler.RouteHandler,
	stopH *handler.StopHandler,
	complaintH *handler.ComplaintHandler,
	occupancyH *handler.OccupancyHandler,
	extras ...interface{},
) *gin.Engine {
	// Los parámetros extra son dependencias opcionales agregadas con el tiempo
	// (WebSocket, adjuntos, gRPC, aforo, etc.). Se identifican por tipo para
	// conservar compatibilidad con los tests y llamadas antiguas a Setup.
	var wsHandler *ws.WSHandler
	var grpcH *handler.GRPCProxyHandler
	var aforoH *handler.AforoHandler
	var recaudoH *handler.RecaudoHandler
	var authLimits *middleware.AuthRateLimiters
	var attachmentH *handler.AttachmentHandler
	var uploadLimiter *middleware.IPRateLimiter
	var pushH *handler.PushTokenHandler
	var telemetryH *handler.TelemetryHandler
	for _, extra := range extras {
		switch value := extra.(type) {
		case *middleware.AuthRateLimiters:
			authLimits = value
		case *handler.AttachmentHandler:
			attachmentH = value
		case *middleware.IPRateLimiter:
			// Limitador de subidas de imágenes (por IP).
			uploadLimiter = value
		case *ws.WSHandler:
			wsHandler = value
		case *handler.GRPCProxyHandler:
			grpcH = value
		case *handler.AforoHandler:
			aforoH = value
		case *handler.RecaudoHandler:
			recaudoH = value
		case *handler.PushTokenHandler:
			pushH = value
		case *handler.TelemetryHandler:
			telemetryH = value
		}
	}
	r := gin.New()
	r.Use(gin.Recovery(), middleware.RequestLogger())
	metrics := middleware.NewMetrics()
	r.Use(metrics.CollectHTTP())

	// ── CORS ──────────────────────────────────────────────────
	r.Use(cors.New(cors.Config{
		AllowOrigins:     corsOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	// ── Health checks & Kubernetes Probes ─────────────────────
	// Endpoints de infraestructura: sin autenticación para probes de Kubernetes.
	// /health se conserva como alias por compatibilidad.
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"service":  "TransitHub API",
			"status":   "ok",
			"version":  "1.0.0",
			"docs":     "/health",
			"api_base": "/api/v1",
			"message":  "Backend operativo. Usa /health o /api/v1 para consultar la API.",
		})
	})
	r.GET("/health", middleware.Healthz)
	r.GET("/healthz", middleware.Healthz)
	r.GET("/readyz", middleware.Readyz(func() error {
		if pool == nil {
			return nil // sin BD, siempre listo (solo simulación)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if pool != nil {
			return pool.Ping(ctx)
		}
		return nil
	}))
	r.GET("/metrics", metrics.Prometheus())

	// ── WebSocket (Pub/Sub — ubicación y aforo de buses) ──────
	r.GET("/ws", gin.WrapH(http.Handler(wsHandler)))

	// ── API v1 ────────────────────────────────────────────────
	api := r.Group("/api/v1")

	// Alias del middleware para mayor legibilidad
	auth := func() gin.HandlerFunc { return middleware.Authenticate(jwtSecret, revStore) }
	optionalAuth := func() gin.HandlerFunc { return middleware.OptionalAuthenticate(jwtSecret, revStore) }

	// Estas guardas se colocan antes de los handlers. En modo degradado (sin BD)
	// main.go no crea los handlers que requieren repositorios y la guarda
	// responde 503 antes de que una llamada pueda desreferenciar nil.
	authDB := middleware.RequireDatabase(authH != nil)
	usersDB := middleware.RequireDatabase(userH != nil)
	busesDB := middleware.RequireDatabase(busH != nil)
	routesDB := middleware.RequireDatabase(routeH != nil)
	complaintsDB := middleware.RequireDatabase(complaintH != nil)

	// Ocupación (público — sin auth para facilitar integración con dispositivos)
	api.POST("/occupancy", occupancyH.Predict)

	// Simulación de sensores/pagos (público — fallback REST del panel DevTools)
	api.POST("/buses/simulate-event", busesDB, busH.SimulateEvent)

	// Control y cálculo estricto de aforo vehicular
	if aforoH != nil {
		aforo := api.Group("/aforo")
		{
			aforo.POST("/calculate", aforoH.CalculateStrict)
			aforo.GET("/bus/:id", aforoH.GetBusAforo)
			aforo.POST("/bus/:id/flow", aforoH.ProcessFlow)
		}
	}

	// Transacciones de recaudo (Bipay / Escolar / Adulto Mayor)
	if recaudoH != nil {
		recaudo := api.Group("/recaudo", middleware.SensitiveDataMasker())
		{
			recaudo.POST("/transactions", recaudoH.CreateTransaction)
			recaudo.GET("/transactions", recaudoH.ListTransactions)
			recaudo.GET("/summary", recaudoH.GetSummary)
		}
	}

	// Recorrido por las calles de las líneas simuladas, para dibujar las rutas
	// recomendadas sin cruzar edificios. Público como los paraderos del mapa.
	api.GET("/mapinfo/micro/route-shapes", handler.RouteShapes)

	// Proxies gRPC hacia los microservicios de clima y transporte de micros
	if grpcH != nil {
		grpcGroup := api.Group("/integrations", auth())
		{
			//grpcGroup.GET("/climate/telemetry", grpcH.ListTelemetry)
			//grpcGroup.GET("/micro/stops", grpcH.ListStops)
			//grpcGroup.GET("/micro/stops/:id", grpcH.GetStop)
			grpcGroup.GET("/micro/routes", grpcH.ListRoutes)
			grpcGroup.GET("/micro/routes/plan", grpcH.PlanRoute)
			grpcGroup.GET("/micro/campuses", grpcH.ListCampuses)
			grpcGroup.GET("/micro/routes/university", grpcH.PlanUniversityRoutes)
		}
		// Rutas entre cualquier origen y destino, según las preferencias del pasajero.
		api.GET("/recommendations/route", auth(), grpcH.RecommendRoutes)

		grpcNoAuth := api.Group("/mapinfo")
		{
			grpcNoAuth.GET("/climate/telemetry", grpcH.ListTelemetry)
			grpcNoAuth.GET("/micro/stops", grpcH.ListStops)
			grpcNoAuth.GET("/micro/stops/:id", grpcH.GetStop)
		}
	}

	// Auth (con validación estricta y sanitización de entrada)
	// Rate limiting por IP contra DoS y fuerza bruta: va primero para cortar el
	// exceso antes de validar el body, verificar JWT o consultar la BD.
	//   credentialsLimit → login y registro (límite estricto)
	//   tokensLimit      → rotación de tokens: refresh, logout y revoke
	credentialsLimit := authLimits.CredentialsMiddleware()
	tokensLimit := authLimits.TokensMiddleware()
	authGroup := api.Group("/auth", authDB)
	{
		authGroup.POST("/register", credentialsLimit, middleware.ValidateUserPayload(), authH.Register)
		authGroup.POST("/login", credentialsLimit, authH.Login)
		authGroup.POST("/refresh", tokensLimit, authH.Refresh)
		authGroup.POST("/logout", tokensLimit, auth(), authH.Logout)
		authGroup.GET("/me", auth(), authH.Me)
		authGroup.POST("/revoke", tokensLimit, auth(), middleware.Authorize("ADMIN"), authH.Revoke)
	}

	// Usuarios: solo administradores (con máscara ?mask=true para privacidad y
	// validación en updates). Sin esto cualquiera podía listar cuentas,
	// cambiar roles o desactivarlas.
	users := api.Group("/users", usersDB, auth(), middleware.Authorize("ADMIN"), middleware.SensitiveDataMasker())
	{
		users.GET("", userH.GetAll)
		users.GET("/", userH.GetAll)
		users.POST("", middleware.ValidateUserPayload(), userH.Create)
		users.POST("/", middleware.ValidateUserPayload(), userH.Create)
		users.GET("/:id", userH.GetByID)
		users.PUT("/:id", middleware.ValidateUserUpdatePayload(), userH.Update)
		users.PATCH("/:id", middleware.ValidateUserUpdatePayload(), userH.Patch)
		users.DELETE("/:id", userH.Delete)
	}

	// Teléfono de la cuenta con sesión para notificaciones push (cualquier rol).
	// Sin base de datos, RequireDatabase responde 503 antes de llegar al handler.
	me := api.Group("/me", middleware.RequireDatabase(pushH != nil), auth())
	{
		me.PUT("/push-token", pushH.Register)
		me.DELETE("/push-token", pushH.Unregister)
	}

	// GPS del modo conductor por HTTP (la app en segundo plano): mapa en vivo y
	// reenvío a micro_telemetry. Mismas reglas que publicar por el WebSocket.
	telemetryGroup := api.Group("/telemetry", middleware.RequireDatabase(telemetryH != nil), auth(), middleware.Authorize("ADMIN", "COMPANY"))
	{
		telemetryGroup.POST("/gps", telemetryH.ReportGPS)
	}

	// Empresas (requiere autenticación; operaciones de admin requieren rol)
	if companyH != nil {
		// Empresas: todas las operaciones son solo para administradores.
		companies := api.Group("/companies", auth(), middleware.Authorize("ADMIN"))
		{
			companies.GET("", companyH.GetAll)
			companies.GET("/", companyH.GetAll)
			companies.GET("/:id", companyH.GetByID)
			companies.POST("", companyH.Create)
			companies.POST("/", companyH.Create)
			companies.PUT("/:id", companyH.Update)
			companies.PATCH("/:id/status", companyH.SetStatus)
		}
	}

	// Auditoría administrativa con enmascaramiento de datos sensibles (?mask=true)
	admin := api.Group("/admin", auth(), middleware.Authorize("ADMIN"), middleware.SensitiveDataMasker())
	{
		admin.GET("/audit", func(c *gin.Context) {
			c.JSON(200, gin.H{
				"success": true,
				"auditTrail": []gin.H{
					{
						"id":         "aud-001",
						"action":     "USER_UPDATE",
						"adminUser":  "admin@transporte.cl",
						"targetUser": "juan.perez@transporte.cl",
						"phone":      "+56912345678",
						"rut":        "12.345.678-9",
						"timestamp":  "2026-09-24T12:00:00Z",
					},
					{
						"id":        "aud-002",
						"action":    "FARE_TRANSACTION_RECONCILE",
						"adminUser": "admin@transporte.cl",
						"cardUid":   "BIP-99887766",
						"timestamp": "2026-09-24T13:30:00Z",
					},
				},
			})
		})
	}

	// Buses (CRUD de micros con soporte para PATCH y roles ADMIN/COMPANY)
	buses := api.Group("/buses", busesDB, optionalAuth())
	{
		buses.GET("", busH.GetAll)
		buses.GET("/", busH.GetAll)
		buses.GET("/:id", busH.GetByID)
		buses.GET("/:id/location", busH.GetLocation)
		buses.POST("", middleware.Authorize("ADMIN", "COMPANY"), busH.Create)
		buses.POST("/", middleware.Authorize("ADMIN", "COMPANY"), busH.Create)
		buses.PUT("/:id", middleware.Authorize("ADMIN", "COMPANY"), busH.Update)
		buses.PATCH("/:id", middleware.Authorize("ADMIN", "COMPANY"), busH.Patch)
		buses.DELETE("/:id", middleware.Authorize("ADMIN", "COMPANY"), busH.Delete)
	}

	// Rutas de transporte
	routes := api.Group("/routes", routesDB, auth())
	{
		routes.GET("", routeH.GetAll)
		routes.GET("/", routeH.GetAll)
		routes.GET("/:id", routeH.GetByID)
		routes.GET("/:id/stops", routeH.GetStops)
		routes.POST("/:id/stops", middleware.Authorize("ADMIN"), routeH.CreateStop)
		routes.GET("/:id/buses", routeH.GetBuses)
		routes.POST("/", middleware.Authorize("ADMIN"), routeH.Create)
		routes.PUT("/:id", middleware.Authorize("ADMIN", "COMPANY"), routeH.Update)
		routes.DELETE("/:id", middleware.Authorize("ADMIN"), routeH.Delete)
	}

	// Paraderos (solo administración)
	if stopH != nil {
		stops := api.Group("/stops", auth())
		{
			stops.GET("/:id", stopH.GetByID)
			stops.POST("/", middleware.Authorize("ADMIN"), stopH.Create)
			stops.PUT("/:id", middleware.Authorize("ADMIN"), stopH.Update)
			stops.DELETE("/:id", middleware.Authorize("ADMIN"), stopH.Delete)
		}
	}

	// Reclamos: creación accesible por pasajeros con validación y sanitización estricta XSS
	api.POST("/complaints", complaintsDB, optionalAuth(), middleware.ValidateComplaintPayload(), complaintH.Create)
	api.POST("/complaints/", complaintsDB, optionalAuth(), middleware.ValidateComplaintPayload(), complaintH.Create)

	// Gestión y consulta de reclamos con soporte de enmascaramiento (?mask=true)
	complaints := api.Group("/complaints", complaintsDB, optionalAuth(), middleware.SensitiveDataMasker())
	{
		// Lista y cifras: solo administración y empresas (cada empresa, las suyas).
		complaints.GET("/stats", auth(), middleware.Authorize("ADMIN", "COMPANY"), complaintH.GetStats)
		complaints.GET("", auth(), middleware.Authorize("ADMIN", "COMPANY"), complaintH.GetAll)
		complaints.GET("/", auth(), middleware.Authorize("ADMIN", "COMPANY"), complaintH.GetAll)
		complaints.GET("/my", middleware.Authorize("PASSENGER"), complaintH.GetMine)
		complaints.GET("/my-complaints", middleware.Authorize("PASSENGER"), complaintH.FindByPassengerID)
		// Detalle: el dueño, su empresa o un administrador (ver complaint_access.go).
		complaints.GET("/:id", auth(), complaintH.GetByID)
		complaints.PUT("/:id/status", auth(), middleware.Authorize("ADMIN", "COMPANY"), complaintH.UpdateStatus)
		complaints.PATCH("/:id/status", auth(), middleware.Authorize("ADMIN", "COMPANY"), complaintH.UpdateStatus)
		complaints.DELETE("/:id", middleware.Authorize("ADMIN"), complaintH.Delete)

		// Imágenes del reclamo: siempre con sesión (los permisos finos los
		// aplica el servicio). Sin almacenamiento disponible responden 503.
		registerAttachmentRoutes(complaints, attachmentH, uploadLimiter, auth)
	}

	return r
}
