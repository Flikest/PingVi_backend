package servicehttp

import (
	"errors"
	"net/http"
	"os"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/Flikest/PingVi_backend/pkg/tokens"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ChartQueryParams struct {
	Timeframe string `form:"timeframe" binding:"required"`
	Symbol    string `form:"symbol" binding:"required"`
}

// getUserIDFromToken выносит повторяющуюся логику проверки JWT-токена
func (s *ServiceDrawing) getUserIDFromToken(ctx *gin.Context) (uuid.UUID, bool) {
	authHeader := ctx.Request.Header.Get("Authorization")
	payload, err := tokens.Verify(authHeader, []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error verifying jwt user token", "error", err)
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return uuid.Nil, false
	}
	return payload.ID, true
}

func (s *ServiceDrawing) AddDrawingElement(ctx *gin.Context) {
	userID, ok := s.getUserIDFromToken(ctx)
	if !ok {
		return
	}

	var body []dto.ChartDrawing
	if err := ctx.ShouldBindJSON(&body); err != nil {
		s.Log.Error("error binding json", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	for i := range body {
		body[i].UserID = userID
		body[i].ZIndex = i
	}

	if err := s.Repository.UpsertDrawings(ctx.Request.Context(), body); err != nil {
		s.Log.Error("error upserting drawings", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save drawings"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *ServiceDrawing) GetDrawingElements(ctx *gin.Context) {
	userID, ok := s.getUserIDFromToken(ctx)
	if !ok {
		return
	}

	var params ChartQueryParams
	if err := ctx.ShouldBindQuery(&params); err != nil {
		s.Log.Error("error binding query params", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	drawings, err := s.Repository.GetDrawings(ctx.Request.Context(), userID, params.Symbol, params.Timeframe)
	if err != nil {
		s.Log.Error("error getting drawing elements", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get drawings"})
		return
	}

	ctx.JSON(http.StatusOK, drawings)
}

func (s *ServiceDrawing) DeleteDrawing(ctx *gin.Context) {
	userID, ok := s.getUserIDFromToken(ctx)
	if !ok {
		return
	}

	paramDrawingID := ctx.Param("drawing_id")
	drawingID, err := uuid.Parse(paramDrawingID)
	if err != nil {
		s.Log.Error("error parsing drawing id", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid drawing_id format"})
		return
	}

	if err := s.Repository.DeleteDrawing(ctx.Request.Context(), userID, drawingID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "drawing not found"})
			return
		}
		s.Log.Error("error deleting drawing element", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete drawing"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *ServiceDrawing) ClearChartDrawings(ctx *gin.Context) {
	userID, ok := s.getUserIDFromToken(ctx)
	if !ok {
		return
	}

	var params ChartQueryParams
	if err := ctx.ShouldBindQuery(&params); err != nil {
		s.Log.Error("error binding query params", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := s.Repository.ClearChartDrawings(ctx.Request.Context(), userID, params.Symbol, params.Timeframe); err != nil {
		s.Log.Error("error clearing drawing elements", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to clear drawings"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"status": "ok"})
}
