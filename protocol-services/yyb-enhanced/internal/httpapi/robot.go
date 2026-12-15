package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"os"
	"strings"
	"yyb_go/internal/auth"

	"github.com/gin-gonic/gin"
	"yyb_go/internal/version"
)

// Robot control routes are separate from the upstream browser and automation APIs.
// They exist only in a managed process and require both loopback and its secret.
func (a *App) registerRobotRoutes(router *gin.Engine) {
	token := os.Getenv("ROBOT_PROTOCOL_TOKEN")
	if os.Getenv("ROBOT_PROTOCOL_MANAGED") != "1" || token == "" {
		return
	}
	// A scoped capability lets an img element load this account's avatar without
	// exposing the process token in a URL or removing browser authentication.
	router.GET("/robot/avatar", func(c *gin.Context) {
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		ip := net.ParseIP(host)
		mac := hmac.New(sha256.New, []byte(token))
		mac.Write([]byte("avatar:" + c.Query("ref")))
		signature, decodeErr := hex.DecodeString(c.Query("signature"))
		if err != nil || ip == nil || !ip.IsLoopback() || decodeErr != nil || !hmac.Equal(signature, mac.Sum(nil)) {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		request := c.Request.Clone(c.Request.Context())
		u := *request.URL
		u.Path = "/accounts/avatar"
		request.URL = &u
		a.handleAccountAvatar(c.Writer, request)
	})
	group := router.Group("/robot", func(c *gin.Context) {
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() ||
			subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+token)) != 1 {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Next()
	})
	group.GET("/health", func(c *gin.Context) {
		v, commit, _ := version.Info()
		c.JSON(http.StatusOK, gin.H{"instance": os.Getenv("ROBOT_PROTOCOL_INSTANCE"), "service": "yyb", "pid": os.Getpid(), "version": v, "commit": commit})
	})
	// Mount the upstream handlers with their original paths, leaving browser auth intact.
	mount := func(method, path string, handler http.HandlerFunc) {
		group.Handle(method, path, func(c *gin.Context) {
			ctx := c.Request.Context()
			// Only the explicitly mounted profile mutations require management rights.
			if strings.HasPrefix(path, "/api/proxy-profiles") && method != http.MethodGet {
				ctx = context.WithValue(ctx, authUserKey, &auth.User{Role: "admin"})
			}
			request := c.Request.Clone(ctx)
			u := *request.URL
			u.Path = strings.TrimPrefix(u.Path, "/robot")
			request.URL = &u
			handler(c.Writer, request)
		})
	}
	mount(http.MethodPost, "/qr", a.handleQRRoot)
	mount(http.MethodGet, "/qr/*path", a.handleQR)
	mount(http.MethodPost, "/qr/*path", a.handleQR)
	mount(http.MethodPost, "/accounts/resync", a.handleAccountResync)
	mount(http.MethodDelete, "/accounts", a.handleAccountsRoot)
	mount(http.MethodPost, "/wxapp/getCode", a.handleGetCode)
	mount(http.MethodPost, "/wxapp/operateWxData", a.handleOperateWXData)
	mount(http.MethodGet, "/api/proxy-profiles", a.handleProxyProfiles)
	mount(http.MethodPost, "/api/proxy-profiles", a.handleProxyProfiles)
	mount(http.MethodPut, "/api/proxy-profiles/*path", a.handleProxyProfiles)
	mount(http.MethodDelete, "/api/proxy-profiles/*path", a.handleProxyProfiles)
	mount(http.MethodGet, "/accounts", a.handleAccountsRoot)
	mount(http.MethodGet, "/accounts/proxy", a.handleAccountProxy)
	mount(http.MethodPut, "/accounts/proxy", a.handleAccountProxy)
	mount(http.MethodPost, "/accounts/proxy/test", a.handleAccountProxyTest)
	group.GET("/account", func(c *gin.Context) {
		acc, ok := a.resolveAccountFromQuery(c.Writer, c.Request)
		if !ok {
			return
		}
		// Reading status must never refresh credentials or allocate dynamic proxies.
		writeJSON(c.Writer, http.StatusOK, gin.H{"status": accountStatus(acc)})
	})
}
