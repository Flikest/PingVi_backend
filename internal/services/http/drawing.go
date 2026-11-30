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

// AddDrawingElement godoc
// @Summary      Сохранить или обновить элементы рисования
// @Description  Принимает массив графических элементов и сохраняет (upsert) их для текущего пользователя
// @Tags         drawing
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        drawings  body      []dto.ChartDrawing  true  "Массив элементов рисования"
// @Success      200       {object}  map[string]string   "status: ok"
// @Failure      400       {object}  map[string]string   "Ошибка валидации JSON"
// @Failure      401       {object}  map[string]string   "Неавторизован"
// @Failure      500       {object}  map[string]string   "Внутренняя ошибка сервера"
// @Router       /v1/drawing [post]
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

// GetDrawingElements godoc
// @Summary      Получить элементы рисования для графика
// @Description  Возвращает список всех сохранённых элементов рисования пользователя по тикеру и таймфрейму
// @Tags         drawing
// @Produce      json
// @Security     ApiKeyAuth
// @Param        symbol     query     string              true  "Тикер инструмента (например, BTCUSDT)"
// @Param        timeframe  query     string              true  "Таймфрейм графика (например, 1h, 15m)"
// @Success      200        {array}   dto.ChartDrawing
// @Failure      400        {object}  map[string]string   "Отсутствуют обязательные query-параметры"
// @Failure      401        {object}  map[string]string   "Неавторизован"
// @Failure      500        {object}  map[string]string   "Внутренняя ошибка сервера"
// @Router       /v1/drawing [get]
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

// DeleteDrawing godoc
// @Summary      Удалить конкретный элемент рисования
// @Description  Удаляет один элемент рисования по его UUID
// @Tags         drawing
// @Produce      json
// @Security     ApiKeyAuth
// @Param        drawing_id  path      string             true  "UUID элемента рисования" Format(uuid)
// @Success      200         {object}  map[string]string  "status: ok"
// @Failure      400         {object}  map[string]string  "Некорректный формат UUID"
// @Failure      401         {object}  map[string]string  "Неавторизован"
// @Failure      404         {object}  map[string]string  "Элемент не найден"
// @Failure      500         {object}  map[string]string  "Внутренняя ошибка сервера"
// @Router       /v1/drawing/{drawing_id} [delete]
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

// ClearChartDrawings godoc
// @Summary      Очистить все рисунки на графике
// @Description  Удаляет все элементы рисования текущего пользователя для указанного тикера и таймфрейма
// @Tags         drawing
// @Produce      json
// @Security     ApiKeyAuth
// @Param        symbol     query     string             true  "Тикер инструмента (например, BTCUSDT)"
// @Param        timeframe  query     string             true  "Таймфрейм графика (например, 1h, 15m)"
// @Success      200        {object}  map[string]string  "status: ok"
// @Failure      400        {object}  map[string]string  "Отсутствуют обязательные query-параметры"
// @Failure      401        {object}  map[string]string  "Неавторизован"
// @Failure      500        {object}  map[string]string  "Внутренняя ошибка сервера"
// @Router       /v1/drawing [delete]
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
