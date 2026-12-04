package controller

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/dto"
	"github.com/touwaeriol/newapi-keyload/service"
)

// GetOptions handles GET /api/option/ (admin): every supported setting with its current value.
func GetOptions(c *gin.Context) {
	values := service.AllOptionValues()
	options := make([]dto.OptionView, 0, len(values))
	for key, value := range values {
		options = append(options, dto.OptionView{Key: key, Value: value})
	}
	sort.Slice(options, func(i, j int) bool { return options[i].Key < options[j].Key })
	common.ApiSuccess(c, options)
}

// UpdateOption handles PUT /api/option/ (admin): {"key": "...", "value": string|number|bool}.
func UpdateOption(c *gin.Context) {
	var req dto.OptionUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil || req.Key == "" {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	var value string
	switch v := req.Value.(type) {
	case nil:
		value = ""
	case string:
		value = v
	case bool:
		value = strconv.FormatBool(v)
	case float64:
		value = strconv.FormatFloat(v, 'f', -1, 64)
	default:
		value = fmt.Sprintf("%v", v)
	}
	if err := service.UpdateOption(req.Key, value); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// GetNotice handles GET /api/notice (public).
func GetNotice(c *gin.Context) {
	common.ApiSuccess(c, service.GetOption(service.OptionNotice))
}

// GetAbout handles GET /api/about (public).
func GetAbout(c *gin.Context) {
	common.ApiSuccess(c, service.GetOption(service.OptionAbout))
}

// GetHomePageContent handles GET /api/home_page_content (public).
func GetHomePageContent(c *gin.Context) {
	common.ApiSuccess(c, service.GetOption(service.OptionHomePageContent))
}
