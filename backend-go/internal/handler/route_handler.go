package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/domain"
	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/repository"
	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/simulation"
)

// RouteHandler maneja los endpoints de rutas.
type RouteHandler struct {
	routeRepo *repository.RouteRepository
	busRepo   *repository.BusRepository
	// users da la empresa de una cuenta COMPANY (ver fleet_access.go).
	users userFinder
}

func NewRouteHandler(routeRepo *repository.RouteRepository, busRepo *repository.BusRepository) *RouteHandler {
	return &RouteHandler{routeRepo: routeRepo, busRepo: busRepo}
}

// GetAll godoc
// GET /api/v1/routes
func (h *RouteHandler) GetAll(c *gin.Context) {
	routes, err := h.routeRepo.FindAll(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener rutas"})
		return
	}
	if routes == nil {
		routes = []domain.Route{}
	}
	c.JSON(http.StatusOK, routes)
}

// GetByID godoc
// GET /api/v1/routes/:id
func (h *RouteHandler) GetByID(c *gin.Context) {
	route, err := h.routeRepo.FindByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener ruta"})
		return
	}
	if route == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ruta no encontrada"})
		return
	}
	c.JSON(http.StatusOK, route)
}

// GetStops godoc
// GET /api/v1/routes/:id/stops
// Las líneas simuladas (route-7A, route-7B, route-1C) no están en la base: si no
// tienen paraderos cargados, se entregan los del simulador, para que el mapa muestre
// la próxima parada de sus micros.
func (h *RouteHandler) GetStops(c *gin.Context) {
	stops, err := h.routeRepo.FindStopsByRouteID(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener paradas"})
		return
	}
	if len(stops) == 0 {
		if simulatedStops, simulated := simulation.RouteStops(c.Param("id")); simulated {
			stops = simulatedStops
		}
	}
	if stops == nil {
		stops = []domain.Stop{}
	}
	c.JSON(http.StatusOK, stops)
}

// CreateStop godoc
// POST /api/v1/routes/:id/stops — admin
func (h *RouteHandler) CreateStop(c *gin.Context) {
	routeID := c.Param("id")
	route, err := h.routeRepo.FindByID(c.Request.Context(), routeID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener ruta"})
		return
	}
	if route == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ruta no encontrada"})
		return
	}

	var body struct {
		Name      string  `json:"name" binding:"required"`
		Latitude  float64 `json:"latitude" binding:"required"`
		Longitude float64 `json:"longitude" binding:"required"`
		Order     int     `json:"order"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	stop, err := h.routeRepo.CreateStop(c.Request.Context(), routeID, body.Name, body.Latitude, body.Longitude, body.Order)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al conectar paradero con ruta"})
		return
	}
	c.JSON(http.StatusCreated, stop)
}

// GetBuses godoc
// GET /api/v1/routes/:id/buses — retorna buses activos en la ruta
func (h *RouteHandler) GetBuses(c *gin.Context) {
	buses, err := h.busRepo.FindActiveByRouteID(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener buses de la ruta"})
		return
	}
	if buses == nil {
		buses = []domain.Bus{}
	}
	c.JSON(http.StatusOK, buses)
}

// Create godoc
// POST /api/v1/routes
func (h *RouteHandler) Create(c *gin.Context) {
	var body struct {
		Name        string  `json:"name" binding:"required"`
		Code        string  `json:"code" binding:"required"`
		Description *string `json:"description"`
		CompanyID   string  `json:"companyId" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	route, err := h.routeRepo.Create(c.Request.Context(), body.Name, body.Code, body.Description, body.CompanyID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al crear ruta"})
		return
	}
	c.JSON(http.StatusCreated, route)
}

// Update godoc
// PUT /api/v1/routes/:id
func (h *RouteHandler) Update(c *gin.Context) {
	var body struct {
		Name        string  `json:"name" binding:"required"`
		Code        string  `json:"code" binding:"required"`
		Description *string `json:"description"`
		IsActive    bool    `json:"isActive"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// Una empresa solo edita sus rutas; una ajena responde 404.
	actor, ok := resolveActor(c, h.users)
	if !ok {
		return
	}
	existing, err := h.routeRepo.FindByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener ruta"})
		return
	}
	if existing == nil || !belongsToActor(actor, existing.CompanyID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ruta no encontrada"})
		return
	}

	route, err := h.routeRepo.Update(c.Request.Context(), c.Param("id"), body.Name, body.Code, body.Description, body.IsActive)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar ruta"})
		return
	}
	if route == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ruta no encontrada"})
		return
	}
	c.JSON(http.StatusOK, route)
}

// Delete godoc
// DELETE /api/v1/routes/:id
func (h *RouteHandler) Delete(c *gin.Context) {
	err := h.routeRepo.Delete(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Ruta no encontrada"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al eliminar ruta"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Ruta eliminada correctamente"})
}
