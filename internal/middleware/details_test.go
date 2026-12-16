package middleware

import (
	"einvoice-access-point/internal/config"
	"einvoice-access-point/internal/data/entities"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
)

func TestGetAdminDetails(t *testing.T) {
	app := fiber.New()

	app.Get("/missing", func(c *fiber.Ctx) error {
		_, err := GetAdminDetails(c)
		if err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusOK)
	})

	app.Get("/invalid", func(c *fiber.Ctx) error {
		c.Locals("adminClaims", &AdminDataClaims{ID: "", Email: "admin@example.com"})
		_, err := GetAdminDetails(c)
		if err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusOK)
	})

	app.Get("/valid", func(c *fiber.Ctx) error {
		c.Locals("adminClaims", &AdminDataClaims{
			ID:        "admin-1",
			Email:     "admin@example.com",
			RoleID:    "role-1",
			IsSandbox: true,
		})
		claims, err := GetAdminDetails(c)
		if err != nil {
			return err
		}
		if claims.ID != "admin-1" || claims.Email != "admin@example.com" || !claims.IsSandbox {
			return fiber.NewError(fiber.StatusInternalServerError, "unexpected claims")
		}
		return c.SendStatus(fiber.StatusOK)
	})

	tests := []struct {
		path       string
		wantStatus int
	}{
		{"/missing", http.StatusUnauthorized},
		{"/invalid", http.StatusUnauthorized},
		{"/valid", http.StatusOK},
	}

	for _, tc := range tests {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test(%s) failed: %v", tc.path, err)
		}
		if resp.StatusCode != tc.wantStatus {
			t.Errorf("%s: got status %d, want %d", tc.path, resp.StatusCode, tc.wantStatus)
		}
	}
}

func TestCreateAdminTokenIncludesIsSandbox(t *testing.T) {
	prevCfg := config.Config
	t.Cleanup(func() { config.Config = prevCfg })

	config.Config = &config.Configuration{
		Server: config.ServerConfiguration{
			Secret:                    "unit-test-secret",
			AccessTokenExpireDuration: 24,
		},
	}

	roleID := uuid.New()
	admin := entities.Admin{
		ID:     uuid.New().String(),
		Name:   "Test Admin",
		Email:  "admin@example.com",
		RoleID: roleID,
	}

	for _, isSandbox := range []bool{true, false} {
		tokenDetail, err := CreateAdminToken(admin, isSandbox)
		if err != nil {
			t.Fatalf("CreateAdminToken(isSandbox=%v) failed: %v", isSandbox, err)
		}

		parsed, err := jwt.ParseWithClaims(tokenDetail.AccessToken, &AdminDataClaims{}, func(*jwt.Token) (interface{}, error) {
			return []byte(config.Config.Server.Secret), nil
		})
		if err != nil {
			t.Fatalf("failed to parse admin token: %v", err)
		}

		claims, ok := parsed.Claims.(*AdminDataClaims)
		if !ok {
			t.Fatalf("expected *AdminDataClaims")
		}
		if claims.IsSandbox != isSandbox {
			t.Errorf("claims.IsSandbox = %v, want %v", claims.IsSandbox, isSandbox)
		}
		if claims.ID != admin.ID || claims.Email != admin.Email || claims.RoleID != roleID.String() {
			t.Errorf("unexpected claims: %+v", claims)
		}
	}
}
