package admin

import (
	"einvoice-access-point/internal/app/subscription"
	"einvoice-access-point/internal/apperror"
	"einvoice-access-point/internal/config"
	"einvoice-access-point/internal/data/database"
	"einvoice-access-point/internal/data/dbinit"
	"einvoice-access-point/internal/data/repositories"
	"einvoice-access-point/internal/middleware"
	"einvoice-access-point/internal/utility"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Handler struct {
	validator *validator.Validate
	logger    *utility.Logger
	svc       *Service
	Db        *database.Database
	TestDB    *database.Database
}

func NewHandler(validator *validator.Validate, logger *utility.Logger, cfg *config.Configuration, db, testDb *database.Database) *Handler {
	prodDB := dbinit.InitDB(db.Postgresql.DB(), false)
	testDB := dbinit.InitDB(testDb.Postgresql.DB(), false)
	svc := NewServiceWithDB(prodDB, testDB, cfg)
	return &Handler{
		validator: validator,
		logger:    logger,
		svc:       svc,
		Db:        db,
		TestDB:    testDb,
	}
}

// @Summary Retrieve all roles
// @Description Retrieve a list of all roles available for admin users
// @Tags Admin Roles
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} RoleListResponseDto "Roles retrieved successfully"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/roles [get]
func (h *Handler) GetRoles(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	roles, err := h.svc.GetRoles(db)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", "Failed to retrieve roles", err, nil)
	}

	var rolesData []RoleResponseDto
	for _, role := range roles {
		rolesData = append(rolesData, RoleResponseDto{
			ID:          role.ID,
			Name:        role.Name,
			Description: role.Description,
		})
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Roles retrieved successfully", rolesData)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Register Admin
// @Description Register a new admin (Requires SuperAdmin privileges)
// @Tags Admin Auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body AdminRegisterDto true "Register request payload"
// @Success 201 {object} utility.Response "Admin created successfully"
// @Failure 400 {object} apperror.AppError "Bad request, validation failed"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 403 {object} apperror.AppError "Forbidden"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/auth/register [post]
func (h *Handler) Register(c *fiber.Ctx) error {
	var req AdminRegisterDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	if err := h.validator.Struct(&req); err != nil {
		rd := utility.BuildErrorResponse(fiber.StatusUnprocessableEntity, "error", "Validation failed", utility.ValidationResponse(err, h.validator), nil)
		return c.Status(fiber.StatusUnprocessableEntity).JSON(rd)
	}

	claims, ok := c.Locals("adminClaims").(*middleware.AdminDataClaims)
	if !ok {
		return apperror.New(fiber.StatusUnauthorized, "error", "Unauthorized", nil, nil)
	}

	isSandbox := claims.IsSandbox

	code, err := h.svc.RegisterAdmin(req, isSandbox)
	if err != nil {
		return apperror.New(code, "error", err.Error(), err, nil)
	}

	h.logger.Info("Admin created successfully")
	rd := utility.BuildSuccessResponse(fiber.StatusCreated, "Admin created successfully", nil)
	return c.Status(code).JSON(rd)
}

// @Summary Login Admin
// @Description Login for admins
// @Tags Admin Auth
// @Accept json
// @Produce json
// @Param data body AdminLoginRequestDto true "Login request payload"
// @Success 200 {object} AdminLoginResponseDto "Login successful"
// @Failure 400 {object} apperror.AppError "Bad request, validation failed"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/auth/login [post]
func (h *Handler) Login(c *fiber.Ctx) error {
	var req AdminLoginRequestDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	if err := h.validator.Struct(&req); err != nil {
		rd := utility.BuildErrorResponse(fiber.StatusUnprocessableEntity, "error", "Validation failed", utility.ValidationResponse(err, h.validator), nil)
		return c.Status(fiber.StatusUnprocessableEntity).JSON(rd)
	}

	respData, code, err := h.svc.LoginAdmin(req, req.IsSandbox)
	if err != nil {
		return apperror.New(code, "error", err.Error(), err, nil)
	}

	h.logger.Info("Admin login successful")
	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Admin login successful", respData)
	return c.Status(code).JSON(rd)
}

// @Summary Toggle Admin Application Mode
// @Description Toggle admin application mode between sandbox and production
// @Tags Admin Auth
// @Produce json
// @Security BearerAuth
// @Success 200 {object} AdminLoginResponseDto "Application mode switched successfully"
// @Failure 400 {object} apperror.AppError "Bad request"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 404 {object} apperror.AppError "Admin not found in target environment"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/auth/toggle-mode [get]
func (h *Handler) ToggleApplicationMode(c *fiber.Ctx) error {
	adminDetails, err := middleware.GetAdminDetails(c)
	if err != nil {
		return apperror.New(fiber.StatusUnauthorized, "error", "unable to get admin claims", err, nil)
	}

	respData, code, err := h.svc.ToggleApplicationMode(adminDetails.Email, adminDetails.IsSandbox)
	if err != nil {
		return apperror.New(code, "error", err.Error(), err, nil)
	}

	h.logger.Info("admin application mode switched successfully")
	rd := utility.BuildSuccessResponse(fiber.StatusOK, "application mode switched successfully", respData)
	return c.Status(code).JSON(rd)
}

func getPagination(c *fiber.Ctx) (int, int) {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	size, _ := strconv.Atoi(c.Query("size", "20"))
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	return page, size
}

// GetBusinesses godoc
// @Summary List Businesses
// @Description Returns a paginated list of all businesses in the system.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Param search query string false "Search query"
// @Success 200 {object} AdminBusinessListResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/businesses [get]
func (h *Handler) GetBusinesses(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	search := c.Query("search", "")
	page, size := getPagination(c)

	businesses, pagination, err := h.svc.GetBusinesses(db, search, page, size)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Businesses retrieved successfully", businesses, pagination)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetAggregators godoc
// @Summary List Aggregators
// @Description Returns a paginated list of all aggregators in the system.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Param search query string false "Search query"
// @Success 200 {object} AdminAggregatorListResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/aggregators [get]
func (h *Handler) GetAggregators(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	search := c.Query("search", "")
	page, size := getPagination(c)

	aggregators, pagination, err := h.svc.GetAggregators(db, search, page, size)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Aggregators retrieved successfully", aggregators, pagination)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetInvoicesByBusiness godoc
// @Summary List Invoices by Business
// @Description Returns a paginated list of invoices for a specific business ID.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param id path string true "Business ID"
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} AdminInvoiceListResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/businesses/invoices/{id} [get]
func (h *Handler) GetInvoicesByBusiness(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	businessID := c.Params("id")
	page, size := getPagination(c)

	invoices, pagination, err := h.svc.GetInvoicesByBusiness(db, businessID, page, size)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Invoices retrieved successfully", invoices, pagination)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetInvoicesByAggregator godoc
// @Summary List Invoices by Aggregator
// @Description Returns a paginated list of invoices for a specific aggregator ID.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param id path string true "Aggregator ID"
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} AdminAggregatorInvoiceListResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/aggregators/invoices/{id} [get]
func (h *Handler) GetInvoicesByAggregator(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	aggregatorID := c.Params("id")
	page, size := getPagination(c)

	invoices, pagination, err := h.svc.GetInvoicesByAggregator(db, aggregatorID, page, size)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Invoices retrieved successfully", invoices, pagination)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetTransactions godoc
// @Summary List Transactions
// @Description Returns a paginated list of all subscription transactions in the system.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} AdminTransactionListResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/transactions [get]
func (h *Handler) GetTransactions(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	page, size := getPagination(c)

	transactions, pagination, err := h.svc.GetTransactions(db, page, size)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Transactions retrieved successfully", transactions, pagination)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetInvoiceStats godoc
// @Summary System Invoice Stats
// @Description Returns system-wide invoice statistics
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Success 200 {object} AdminInvoiceStatsResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/stats/invoices [get]
func (h *Handler) GetInvoiceStats(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	stats, err := h.svc.GetInvoiceStats(db)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Invoice stats retrieved successfully", stats)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetBusinessStats godoc
// @Summary System Business Stats
// @Description Returns system-wide business statistics
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Success 200 {object} AdminBusinessStatsResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/stats/businesses [get]
func (h *Handler) GetBusinessStats(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	stats, err := h.svc.GetBusinessStats(db)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Business stats retrieved successfully", stats)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetOverviewStats godoc
// @Summary Admin Overview Stats
// @Description Returns overview stats for invoices, companies, API calls, and registrations based on timeframe.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param timeframe query string false "Timeframe: today, 7_days, 30_days, custom"
// @Param start_date query string false "Custom start date (YYYY-MM-DD)"
// @Param end_date query string false "Custom end date (YYYY-MM-DD)"
// @Success 200 {object} AdminOverviewStatsResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/stats/overview [get]
func (h *Handler) GetOverviewStats(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	timeframe := c.Query("timeframe", "30_days") // default to 30_days
	customStartDate := c.Query("start_date", "")
	customEndDate := c.Query("end_date", "")

	stats, err := h.svc.GetOverviewStats(db, timeframe, customStartDate, customEndDate)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Overview stats retrieved successfully", stats)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// CreateBusiness godoc
// @Summary Create Business
// @Description Creates a new business (admin only).
// @Tags Admin Operations
// @Accept json
// @Produce json
// @Param data body AdminCreateBusinessDto true "Business request payload"
// @Success 201 {object} utility.Response "Business created successfully"
// @Failure 400 {object} apperror.AppError
// @Failure 422 {object} apperror.AppError
// @Failure 500 {object} apperror.AppError
// @Router /admin/businesses [post]
func (h *Handler) CreateBusiness(c *fiber.Ctx) error {
	var req AdminCreateBusinessDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	if err := h.validator.Struct(&req); err != nil {
		rd := utility.BuildErrorResponse(fiber.StatusUnprocessableEntity, "error", "Validation failed", utility.ValidationResponse(err, h.validator), nil)
		return c.Status(fiber.StatusUnprocessableEntity).JSON(rd)
	}

	claims, ok := c.Locals("adminClaims").(*middleware.AdminDataClaims)
	if !ok {
		return apperror.New(fiber.StatusUnauthorized, "error", "Unauthorized", nil, nil)
	}

	err := h.svc.CreateBusiness(req, claims.IsSandbox)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			return apperror.New(fiber.StatusBadRequest, "error", err.Error(), nil, nil)
		}
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusCreated, "Business created successfully", nil)
	return c.Status(fiber.StatusCreated).JSON(rd)
}

// GetBusinessDailyInvoiceStats godoc
// @Summary Business Daily Invoice Stats
// @Description Returns daily invoice stats (last 14 days) and aggregated stats for a specific business.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param id path string true "Business ID"
// @Success 200 {object} AdminBusinessDailyStatsResponseDto
// @Failure 500 {object} apperror.AppError
// @Router /admin/businesses/stats{id} [get]
func (h *Handler) GetBusinessDailyInvoiceStats(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	businessID := c.Params("id")
	if strings.TrimSpace(businessID) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "business id is required", nil, nil)
	}

	stats, err := h.svc.GetBusinessDailyInvoiceStatsDto(db, businessID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return apperror.New(fiber.StatusNotFound, "error", "business not found", nil, nil)
		}
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Business daily invoice stats retrieved successfully", stats)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// UpdateBusiness godoc
// @Summary Update Business
// @Description Updates business details and status.
// @Tags Admin Operations
// @Accept json
// @Produce json
// @Param id path string true "Business ID"
// @Param data body AdminUpdateBusinessDto true "Business update payload"
// @Success 200 {object} utility.Response "Business updated successfully"
// @Failure 400 {object} apperror.AppError
// @Failure 404 {object} apperror.AppError
// @Failure 500 {object} apperror.AppError
// @Router /admin/businesses/{id} [put]
func (h *Handler) UpdateBusiness(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	businessID := c.Params("id")
	if strings.TrimSpace(businessID) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "business id is required", nil, nil)
	}

	var req AdminUpdateBusinessDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	err = h.svc.UpdateBusiness(db, businessID, req)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return apperror.New(fiber.StatusNotFound, "error", "business not found", nil, nil)
		}
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Business updated successfully", nil)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetBusinessAggregatorInfo godoc
// @Summary Business Aggregator Info
// @Description Returns current aggregator ID and relationship history for a business.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param id path string true "Business ID"
// @Success 200 {object} AdminBusinessAggregatorInfoResponse
// @Failure 400 {object} apperror.AppError
// @Failure 404 {object} apperror.AppError
// @Failure 500 {object} apperror.AppError
// @Router /admin/businesses/aggregator/{id} [get]
func (h *Handler) GetBusinessAggregatorInfo(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	businessID := c.Params("id")
	if strings.TrimSpace(businessID) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "business id is required", nil, nil)
	}

	info, err := h.svc.GetBusinessAggregatorInfo(db, businessID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return apperror.New(fiber.StatusNotFound, "error", "business not found", nil, nil)
		}
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Business aggregator info retrieved successfully", info)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetBusinessInfo godoc
// @Summary Business Info
// @Description Returns business details and associated aggregator info for a business.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param id path string true "Business ID"
// @Success 200 {object} AdminBusinessInfoResponse
// @Failure 400 {object} apperror.AppError
// @Failure 404 {object} apperror.AppError
// @Failure 500 {object} apperror.AppError
// @Router /admin/businesses/{id} [get]
func (h *Handler) GetBusinessInfo(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	businessID := c.Params("id")
	if strings.TrimSpace(businessID) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "business id is required", nil, nil)
	}

	info, err := h.svc.GetBusinessInfo(db, businessID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return apperror.New(fiber.StatusNotFound, "error", "business not found", nil, nil)
		}
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Business info retrieved successfully", info)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// CreateAggregator godoc
// @Summary Create Aggregator
// @Description Creates a new aggregator (admin only).
// @Tags Admin Operations
// @Accept json
// @Produce json
// @Param data body AdminCreateAggregatorDto true "Aggregator request payload"
// @Success 201 {object} utility.Response "Aggregator created successfully"
// @Failure 400 {object} apperror.AppError
// @Failure 422 {object} apperror.AppError
// @Failure 500 {object} apperror.AppError
// @Router /admin/aggregators [post]
func (h *Handler) CreateAggregator(c *fiber.Ctx) error {
	var req AdminCreateAggregatorDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	if err := h.validator.Struct(&req); err != nil {
		rd := utility.BuildErrorResponse(fiber.StatusUnprocessableEntity, "error", "Validation failed", utility.ValidationResponse(err, h.validator), nil)
		return c.Status(fiber.StatusUnprocessableEntity).JSON(rd)
	}

	claims, ok := c.Locals("adminClaims").(*middleware.AdminDataClaims)
	if !ok {
		return apperror.New(fiber.StatusUnauthorized, "error", "Unauthorized", nil, nil)
	}

	err := h.svc.CreateAggregator(req, claims.IsSandbox)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			return apperror.New(fiber.StatusBadRequest, "error", err.Error(), nil, nil)
		}
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusCreated, "Aggregator created successfully", nil)
	return c.Status(fiber.StatusCreated).JSON(rd)
}

// UpdateAggregator godoc
// @Summary Update Aggregator
// @Description Updates aggregator details and status.
// @Tags Admin Operations
// @Accept json
// @Produce json
// @Param id path string true "Aggregator ID"
// @Param data body AdminUpdateBusinessDto true "Aggregator update payload"
// @Success 200 {object} utility.Response "Aggregator updated successfully"
// @Failure 400 {object} apperror.AppError
// @Failure 500 {object} apperror.AppError
// @Router /admin/aggregators/{id} [put]
func (h *Handler) UpdateAggregator(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	aggregatorID := c.Params("id")
	if strings.TrimSpace(aggregatorID) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "aggregator id is required", nil, nil)
	}

	var req AdminUpdateBusinessDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	err = h.svc.UpdateAggregator(db, aggregatorID, req)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return apperror.New(fiber.StatusNotFound, "error", "aggregator not found", nil, nil)
		}
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Aggregator updated successfully", nil)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetAggregatorInfo godoc
// @Summary Aggregator Info
// @Description Returns stats and associated companies for an aggregator.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param id path string true "Aggregator ID"
// @Success 200 {object} AdminAggregatorInfoResponse
// @Failure 400 {object} apperror.AppError
// @Failure 404 {object} apperror.AppError
// @Failure 500 {object} apperror.AppError
// @Router /admin/aggregators/{id} [get]
func (h *Handler) GetAggregatorInfo(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	aggregatorID := c.Params("id")
	if strings.TrimSpace(aggregatorID) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "aggregator id is required", nil, nil)
	}

	info, err := h.svc.GetAggregatorInfo(db, aggregatorID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return apperror.New(fiber.StatusNotFound, "error", "aggregator not found", nil, nil)
		}
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Aggregator info retrieved successfully", info)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetAggregatorInvitations godoc
// @Summary Aggregator Invitations
// @Description Returns pending invitations sent by an aggregator.
// @Tags Admin Queries
// @Accept json
// @Produce json
// @Param id path string true "Aggregator ID"
// @Success 200 {object} AdminAggregatorInvitationsResponse
// @Failure 500 {object} apperror.AppError
// @Router /admin/aggregators/invitations/{id} [get]
func (h *Handler) GetAggregatorInvitations(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	aggregatorID := c.Params("id")
	invitations, err := h.svc.GetAggregatorInvitations(db, aggregatorID)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Aggregator invitations retrieved successfully", invitations)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// GetBusinessInvoiceDetail godoc
// @Summary Get Specific Invoice of a Business
// @Description Retrieve the full details of a specific invoice for a given business by business ID and invoice ID, invoice number, or IRN.
// @Tags Admin Invoices
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Business ID"
// @Param invoice_id path string true "Invoice ID, Invoice Number, or IRN"
// @Success 200 {object} AdminInvoiceDetailResponseDto "Invoice details retrieved successfully"
// @Failure 400 {object} apperror.AppError "Bad request"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 404 {object} apperror.AppError "Invoice or business not found"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/businesses/invoices/{id}/{invoice_id} [get]
func (h *Handler) GetBusinessInvoiceDetail(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	businessID := c.Params("id")
	invoiceID := c.Params("invoice_id")
	if businessID == "" || invoiceID == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "business id and invoice id are required", nil, nil)
	}

	invoice, err := h.svc.GetBusinessInvoiceDetail(db, businessID, invoiceID)
	if err != nil {
		return apperror.New(fiber.StatusNotFound, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Invoice details retrieved successfully", invoice)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// DownloadInvoice godoc
// @Summary Download Invoice
// @Description Download decrypted invoice as PDF/data by Invoice ID, Invoice Number, or IRN.
// @Tags Admin Invoices
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Invoice ID, Invoice Number, or IRN"
// @Param is_sandbox query bool false "Force query sandbox environment"
// @Success 200 {object} AdminDownloadInvoiceResponseDto "Invoice downloaded successfully"
// @Failure 400 {object} apperror.AppError "Bad request"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 404 {object} apperror.AppError "Invoice not found"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/invoices/download/{id} [get]
func (h *Handler) DownloadInvoice(c *fiber.Ctx) error {
	claims, ok := c.Locals("adminClaims").(*middleware.AdminDataClaims)
	if !ok {
		return apperror.New(fiber.StatusUnauthorized, "error", "Unauthorized", nil, nil)
	}

	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	identifier := c.Params("id")
	if identifier == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "invoice identifier is required", nil, nil)
	}

	isSandbox := claims.IsSandbox
	if querySandbox := c.Query("is_sandbox"); querySandbox != "" {
		if parsed, err := strconv.ParseBool(querySandbox); err == nil {
			isSandbox = parsed
		}
	}

	respData, errDetails, err := h.svc.DownloadInvoice(db, identifier, isSandbox)
	if err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", err.Error(), errDetails, nil)
	}

	h.logger.Info("Invoice downloaded successfully by admin", "identifier", identifier)
	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Invoice downloaded successfully", respData)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Retrieve Subscriptions
// @Description Retrieve a paginated list of subscriptions with status, expiration tracking, business and aggregator details
// @Tags Admin Subscriptions
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Items per page" default(10)
// @Param status query string false "Filter by status: active, expiring_soon, expired, all" default(all)
// @Param expiring_days query int false "Filter subscriptions expiring within N days"
// @Param search query string false "Search by business name, email, company, aggregator, or plan"
// @Param business_id query string false "Filter by business ID"
// @Param aggregator_id query string false "Filter by aggregator ID"
// @Param plan_id query string false "Filter by plan ID"
// @Success 200 {object} AdminSubscriptionListResponseDto "Subscriptions retrieved successfully"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/subscriptions [get]
func (h *Handler) GetSubscriptions(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	page, _ := strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.Query("page_size", "10"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	expiringDays, _ := strconv.Atoi(c.Query("expiring_days", "0"))

	filter := repositories.AdminSubscriptionFilter{
		Status:       c.Query("status", "all"),
		ExpiringDays: expiringDays,
		Search:       c.Query("search", ""),
		BusinessID:   c.Query("business_id", ""),
		AggregatorID: c.Query("aggregator_id", ""),
		PlanID:       c.Query("plan_id", ""),
	}

	subscriptions, pagination, err := h.svc.GetSubscriptions(db, filter, page, pageSize)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", "Failed to retrieve subscriptions", err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Subscriptions retrieved successfully", subscriptions)
	rd.Pagination = pagination
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Retrieve Subscription Details
// @Description Retrieve details of a single subscription including reminder logs and transaction history
// @Tags Admin Subscriptions
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Subscription ID"
// @Success 200 {object} AdminSubscriptionDetailResponseDto "Subscription retrieved successfully"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 404 {object} apperror.AppError "Subscription not found"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/subscriptions/{id} [get]
func (h *Handler) GetSubscriptionByID(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	id := c.Params("id")
	if id == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "Subscription ID is required", nil, nil)
	}

	detail, err := h.svc.GetSubscriptionByID(db, id)
	if err != nil {
		return apperror.New(fiber.StatusNotFound, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Subscription details retrieved successfully", detail)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Subscription Statistics & Expiration Overview
// @Description Retrieve subscription metrics including active, expired, and upcoming expirations in 3, 7, and 14 days
// @Tags Admin Subscriptions
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} AdminSubscriptionStatsResponseDto "Subscription stats retrieved successfully"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/subscriptions/stats [get]
func (h *Handler) GetSubscriptionStats(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	stats, err := h.svc.GetSubscriptionStats(db)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", "Failed to retrieve subscription stats", err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Subscription stats retrieved successfully", stats)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary List Subscription Plans
// @Description Retrieve all subscription plans with active and total subscriber counts
// @Tags Admin Subscription Plans
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} AdminPlanListResponseDto "Subscription plans retrieved successfully"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/plans [get]
func (h *Handler) GetSubscriptionPlans(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	plans, err := h.svc.GetSubscriptionPlans(db)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", "Failed to retrieve subscription plans", err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Subscription plans retrieved successfully", plans)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Retrieve Subscription Plan Details
// @Description Retrieve details of a single subscription plan by ID
// @Tags Admin Subscription Plans
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Plan ID"
// @Success 200 {object} AdminPlanDetailResponseDto "Subscription plan retrieved successfully"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 404 {object} apperror.AppError "Plan not found"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/plans/{id} [get]
func (h *Handler) GetSubscriptionPlanByID(c *fiber.Ctx) error {
	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	id := c.Params("id")
	if strings.TrimSpace(id) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "Plan ID is required", nil, nil)
	}

	plan, err := h.svc.GetSubscriptionPlanByID(db, id)
	if err != nil {
		return apperror.New(fiber.StatusNotFound, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Subscription plan retrieved successfully", plan)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Create Subscription Plan
// @Description Exclusive to Admin. Creates a new subscription plan with pricing, quota, and reminder intervals
// @Tags Admin Subscription Plans
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body AdminCreatePlanDto true "Plan creation payload"
// @Success 201 {object} AdminPlanDetailResponseDto "Subscription plan created successfully"
// @Failure 400 {object} apperror.AppError "Bad request"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 422 {object} entities.Response "Validation error"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/plans [post]
func (h *Handler) CreateSubscriptionPlan(c *fiber.Ctx) error {
	var req AdminCreatePlanDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	if err := h.validator.Struct(&req); err != nil {
		rd := utility.BuildErrorResponse(fiber.StatusUnprocessableEntity, "error", "Validation failed", utility.ValidationResponse(err, h.validator), nil)
		return c.Status(fiber.StatusUnprocessableEntity).JSON(rd)
	}

	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	plan, err := h.svc.CreateSubscriptionPlan(db, req)
	if err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusCreated, "Subscription plan created successfully", plan)
	return c.Status(fiber.StatusCreated).JSON(rd)
}

// @Summary Update Subscription Plan
// @Description Updates plan details (name, amount, quota, cycle, reminder intervals, status)
// @Tags Admin Subscription Plans
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Plan ID"
// @Param data body AdminUpdatePlanDto true "Plan update payload"
// @Success 200 {object} AdminPlanDetailResponseDto "Subscription plan updated successfully"
// @Failure 400 {object} apperror.AppError "Bad request"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 404 {object} apperror.AppError "Plan not found"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/plans/{id} [patch]
func (h *Handler) UpdateSubscriptionPlan(c *fiber.Ctx) error {
	id := c.Params("id")
	if strings.TrimSpace(id) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "Plan ID is required", nil, nil)
	}

	var req AdminUpdatePlanDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	if err := h.validator.Struct(&req); err != nil {
		rd := utility.BuildErrorResponse(fiber.StatusUnprocessableEntity, "error", "Validation failed", utility.ValidationResponse(err, h.validator), nil)
		return c.Status(fiber.StatusUnprocessableEntity).JSON(rd)
	}

	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	plan, err := h.svc.UpdateSubscriptionPlan(db, id, req)
	if err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Subscription plan updated successfully", plan)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Toggle Plan Status (Activate/Deactivate)
// @Description Activates or deactivates a subscription plan
// @Tags Admin Subscription Plans
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Plan ID"
// @Success 200 {object} entities.Response "Subscription plan status updated successfully"
// @Failure 400 {object} apperror.AppError "Bad request"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 404 {object} apperror.AppError "Plan not found"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/plans/status/{id} [patch]
func (h *Handler) ToggleSubscriptionPlanStatus(c *fiber.Ctx) error {
	id := c.Params("id")
	if strings.TrimSpace(id) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "Plan ID is required", nil, nil)
	}

	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	action, err := h.svc.ToggleSubscriptionPlanStatus(db, id)
	if err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, fmt.Sprintf("Subscription plan %s successfully", action), nil)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Delete Subscription Plan
// @Description Deletes a subscription plan if no active subscriptions are running on it
// @Tags Admin Subscription Plans
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Plan ID"
// @Param force query bool false "Force delete even if active subscriptions exist"
// @Success 200 {object} entities.Response "Subscription plan deleted successfully"
// @Failure 400 {object} apperror.AppError "Cannot delete plan with active subscriptions"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 404 {object} apperror.AppError "Plan not found"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/plans/{id} [delete]
func (h *Handler) DeleteSubscriptionPlan(c *fiber.Ctx) error {
	id := c.Params("id")
	if strings.TrimSpace(id) == "" {
		return apperror.New(fiber.StatusBadRequest, "error", "Plan ID is required", nil, nil)
	}

	force, _ := strconv.ParseBool(c.Query("force"))

	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	if err := h.svc.DeleteSubscriptionPlan(db, id, force); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", err.Error(), err, nil)
	}

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Subscription plan deleted successfully", nil)
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Manually Subscribe Business (Offline Payment)
// @Description Super Admin only. Records an offline payment (e.g. bank transfer) and activates the business subscription.
// @Description If the business already has an active subscription, the new cycle is added to the current expiry and unused invoices carry over.
// @Description The business must be managed by an aggregator. payment_reference must be unique.
// @Tags Admin Subscriptions
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body AdminManualSubscribeDto true "Offline payment details"
// @Success 201 {object} AdminManualSubscribeResponseDto "Subscription activated successfully"
// @Failure 400 {object} apperror.AppError "Bad request"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 403 {object} apperror.AppError "Forbidden: Super Admin only"
// @Failure 404 {object} apperror.AppError "Business or plan not found"
// @Failure 409 {object} apperror.AppError "Payment reference already recorded"
// @Failure 422 {object} entities.Response "Validation error"
// @Failure 500 {object} apperror.AppError "Internal server error"
// @Router /admin/subscriptions [post]
func (h *Handler) ManualSubscribeBusiness(c *fiber.Ctx) error {
	var req AdminManualSubscribeDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	if err := h.validator.Struct(&req); err != nil {
		rd := utility.BuildErrorResponse(fiber.StatusUnprocessableEntity, "error", "Validation failed", utility.ValidationResponse(err, h.validator), nil)
		return c.Status(fiber.StatusUnprocessableEntity).JSON(rd)
	}

	claims, ok := c.Locals("adminClaims").(*middleware.AdminDataClaims)
	if !ok || claims == nil {
		return apperror.New(fiber.StatusUnauthorized, "error", "Unauthorized", nil, nil)
	}

	rawDb, err := middleware.GetDatabase(c)
	if err != nil {
		return apperror.New(fiber.StatusInternalServerError, "error", err.Error(), err, nil)
	}
	db := dbinit.InitDB(rawDb, false)

	data, status, err := h.svc.ManualSubscribeBusiness(db, req, claims.ID, claims.Email)
	if err != nil {
		return apperror.New(status, "error", err.Error(), err, nil)
	}

	message := "Subscription activated successfully"
	if data.Renewed {
		message = "Subscription extended successfully"
	}

	rd := utility.BuildSuccessResponse(fiber.StatusCreated, message, nil)
	return c.Status(fiber.StatusCreated).JSON(rd)
}

// @Summary Get Direct Subscription Enforcement Status
// @Description Super Admin only. Retrieves whether direct businesses are required to have active subscriptions to upload invoices
// @Tags Admin Subscriptions
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} SubscriptionEnforcementResponseDto "Enforcement status retrieved successfully"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 403 {object} apperror.AppError "Forbidden: Super Admin only"
// @Router /admin/subscriptions/enforcement [get]
func (h *Handler) GetSubscriptionEnforcement(c *fiber.Ctx) error {
	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Enforcement setting retrieved successfully", SubscriptionEnforcementDto{
		EnforceDirectSubscriptions: subscription.IsDirectSubscriptionEnforced(),
	})
	return c.Status(fiber.StatusOK).JSON(rd)
}

// @Summary Toggle Direct Subscription Enforcement
// @Description Super Admin only. Enables or disables subscription enforcement on direct invoice uploads
// @Tags Admin Subscriptions
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body SubscriptionEnforcementDto true "Enforcement toggle payload"
// @Success 200 {object} SubscriptionEnforcementResponseDto "Enforcement status updated successfully"
// @Failure 400 {object} apperror.AppError "Bad request"
// @Failure 401 {object} apperror.AppError "Unauthorized"
// @Failure 403 {object} apperror.AppError "Forbidden: Super Admin only"
// @Router /admin/subscriptions/enforcement [patch]
func (h *Handler) UpdateSubscriptionEnforcement(c *fiber.Ctx) error {
	var req SubscriptionEnforcementDto
	if err := c.BodyParser(&req); err != nil {
		return apperror.New(fiber.StatusBadRequest, "error", "Failed to parse request body", err, nil)
	}

	subscription.SetDirectSubscriptionEnforced(req.EnforceDirectSubscriptions)

	rd := utility.BuildSuccessResponse(fiber.StatusOK, "Enforcement setting updated successfully", SubscriptionEnforcementDto{
		EnforceDirectSubscriptions: subscription.IsDirectSubscriptionEnforced(),
	})
	return c.Status(fiber.StatusOK).JSON(rd)
}
