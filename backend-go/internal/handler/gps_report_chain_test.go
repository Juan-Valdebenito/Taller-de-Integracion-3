package handler

import (
	"context"
	"testing"
	"time"

	microv1 "github.com/Juan-Valdebenito/Taller-de-Integracion-3/proto/gen/go/micro/v1"
	"google.golang.org/grpc/metadata"

	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/domain/service"
	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/gpsreport"
	ws "github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/websocket"
)

type receivedReport struct {
	request *microv1.ReportPositionsRequest
	keys    []string
}

type gpsMicroServer struct {
	microv1.UnimplementedMicroServiceServer
	reports chan receivedReport
}

func (server *gpsMicroServer) ReportPositions(requestContext context.Context, request *microv1.ReportPositionsRequest) (*microv1.ReportPositionsResponse, error) {
	server.reports <- receivedReport{request, metadata.ValueFromIncomingContext(requestContext, "x-admin-key")}
	return &microv1.ReportPositionsResponse{Accepted: int32(len(request.GetPositions()))}, nil
}

// Las micros publicadas en el Hub llegan a micro_service por gRPC real, con la clave
// interna y la línea traducida. Las simuladas llegan marcadas.
func TestGPSReportChain(t *testing.T) {
	server := &gpsMicroServer{reports: make(chan receivedReport, 2)}
	routeCode := func(_ context.Context, routeID string) (string, error) {
		return map[string]string{"id-de-la-base": "7B"}[routeID], nil
	}
	reporter := gpsreport.NewReporter(startMicroClientWith(t, server), gpsreport.NewLineResolver(MicroLineID, routeCode))
	hub := ws.NewHub(service.NewOccupancyService())
	hub.SetPositionRecorder(reporter)
	go hub.Run()
	runContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	go reporter.Run(runContext)
	hub.PublishInternal(ws.BusLocationData{BusID: "sim-1", RouteID: "route-7B", Latitude: -38.7, Longitude: -72.6})
	hub.PublishInternal(ws.BusLocationData{BusID: "bus-1", RouteID: "id-de-la-base", Latitude: -38.71, Longitude: -72.61})

	// Las dos pueden llegar en el mismo envío o en dos seguidos.
	received := map[string]*microv1.BusPosition{}
	for len(received) < 2 {
		select {
		case report := <-server.reports:
			if len(report.keys) != 1 || report.keys[0] != "clave-de-prueba" {
				t.Fatalf("received %d keys, want only the configured one", len(report.keys))
			}
			for _, position := range report.request.GetPositions() {
				received[position.GetBusId()] = position
			}
		case <-time.After(3 * gpsreport.SendInterval):
			t.Fatalf("received %v, want both buses", received)
		}
	}
	real, simulated := received["bus-1"], received["sim-1"]
	if real == nil || real.GetRouteId() != "L7B" || real.GetSimulated() || real.GetLatitude() != -38.71 || real.GetLongitude() != -72.61 ||
		time.Since(time.UnixMilli(real.GetUnixMillis())) > time.Minute {
		t.Fatalf("real bus = %v", real)
	}
	if simulated == nil || simulated.GetRouteId() != "L7B" || !simulated.GetSimulated() {
		t.Fatalf("simulated bus = %v", simulated)
	}
}
