package handler

import (
	"net/http"
	"strconv"

	"url_shortner_backend/internal/admin/service"

	"github.com/labstack/echo/v4"
)

func (h *AdminHandler) GetTopURLs(c echo.Context) error {
	rangeParam := c.QueryParam("range")
	if rangeParam == "" {
		rangeParam = "7d"
	}

	limit := int32(10)
	if l, err := strconv.Atoi(c.QueryParam("limit")); err == nil && l > 0 {
		limit = int32(l)
	}

	output, err := h.Svc.GetTopURLs(c.Request().Context(), service.GetTopURLsInput{
		Range: rangeParam,
		Limit: limit,
	})
	if err != nil {
		return c.JSON(http.StatusInternalServerError, ErrorRes{Error: "failed to get top urls"})
	}

	return c.JSON(http.StatusOK, output)
}
