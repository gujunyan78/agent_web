package services

import (
	"fmt"
	"testing"
	"time"

	"agent_web/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	// Create tables for testing
	if err := db.AutoMigrate(&models.User{}, &models.TopUp{}, &models.QuotaData{}, &models.Log{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func TestApplyDataScope_PlatformAdmin(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	scope := models.DataScope{Role: "platform_admin"}
	query := svc.applyDataScope(db.Model(&models.User{}), scope)

	// platform_admin should not add any WHERE clause beyond the model
	stmt := query.Statement
	query.Find(&[]models.User{})
	sql := query.Statement.SQL.String()
	_ = stmt
	// Just verify it doesn't error and returns a valid query
	if query.Error != nil {
		t.Fatalf("unexpected error: %v", query.Error)
	}
	_ = sql
}

func TestApplyDataScope_AgentAdmin(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	// Insert test data
	db.Create(&models.User{ID: 1, Username: "u1", Domain: "example.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "u2", Domain: "other.com", Channel: "ch2"})

	scope := models.DataScope{Role: "agent_admin", Domain: "example.com"}
	var users []models.User
	err := svc.applyDataScope(db.Model(&models.User{}), scope).Find(&users).Error
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("expected 1 user, got %d", len(users))
	}
	if users[0].Domain != "example.com" {
		t.Errorf("expected domain example.com, got %s", users[0].Domain)
	}
}

func TestApplyDataScope_Sales(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "u1", Domain: "example.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "u2", Domain: "example.com", Channel: "ch2"})
	db.Create(&models.User{ID: 3, Username: "u3", Domain: "other.com", Channel: "ch1"})

	scope := models.DataScope{Role: "sales", Domain: "example.com", ChannelID: "ch1"}
	var users []models.User
	err := svc.applyDataScope(db.Model(&models.User{}), scope).Find(&users).Error
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("expected 1 user, got %d", len(users))
	}
	if users[0].Username != "u1" {
		t.Errorf("expected user u1, got %s", users[0].Username)
	}
}

func TestApplyDataScope_UnknownRole(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "u1", Domain: "example.com"})

	scope := models.DataScope{Role: "unknown"}
	var users []models.User
	err := svc.applyDataScope(db.Model(&models.User{}), scope).Find(&users).Error
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(users) != 0 {
		t.Fatalf("expected 0 users for unknown role, got %d", len(users))
	}
}

func TestBaseCustomerQuery_FiltersSoftDeleted(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	// Insert active and soft-deleted users
	db.Create(&models.User{ID: 1, Username: "active", Domain: "example.com"})
	db.Exec("INSERT INTO users (id, username, domain, deleted_at) VALUES (2, 'deleted', 'example.com', '2024-01-01')")

	scope := models.DataScope{Role: "platform_admin"}
	var users []models.User
	err := svc.baseCustomerQuery(scope).Find(&users).Error
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("expected 1 active user, got %d", len(users))
	}
	if users[0].Username != "active" {
		t.Errorf("expected active user, got %s", users[0].Username)
	}
}

func TestBaseCustomerQuery_CombinesScopeAndSoftDelete(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "u1", Domain: "a.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "u2", Domain: "b.com", Channel: "ch1"})
	db.Exec("INSERT INTO users (id, username, domain, channel, deleted_at) VALUES (3, 'u3', 'a.com', 'ch1', '2024-01-01')")

	scope := models.DataScope{Role: "agent_admin", Domain: "a.com"}
	var users []models.User
	err := svc.baseCustomerQuery(scope).Find(&users).Error
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should only return u1 (a.com, not deleted)
	if len(users) != 1 {
		t.Fatalf("expected 1 user, got %d", len(users))
	}
	if users[0].Username != "u1" {
		t.Errorf("expected u1, got %s", users[0].Username)
	}
}

func TestGetCustomers_DefaultPagination(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	// Insert 25 users
	for i := 1; i <= 25; i++ {
		db.Create(&models.User{ID: uint(i), Username: fmt.Sprintf("user%d", i), Domain: "a.com"})
	}

	scope := models.DataScope{Role: "platform_admin"}
	customers, total, err := svc.GetCustomers(scope, "", 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 25 {
		t.Errorf("expected total 25, got %d", total)
	}
	// Default pageSize=20 when 0 is passed
	if len(customers) != 20 {
		t.Errorf("expected 20 customers, got %d", len(customers))
	}
	// Should be ordered by id DESC
	if customers[0].ID != 25 {
		t.Errorf("expected first customer ID 25, got %d", customers[0].ID)
	}
}

func TestGetCustomers_Pagination(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	for i := 1; i <= 10; i++ {
		db.Create(&models.User{ID: uint(i), Username: fmt.Sprintf("user%d", i), Domain: "a.com"})
	}

	scope := models.DataScope{Role: "platform_admin"}
	customers, total, err := svc.GetCustomers(scope, "", 2, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 10 {
		t.Errorf("expected total 10, got %d", total)
	}
	if len(customers) != 3 {
		t.Errorf("expected 3 customers, got %d", len(customers))
	}
	// Page 2 with pageSize 3, ordered by id DESC: ids 10,9,8 | 7,6,5 | ...
	if customers[0].ID != 7 {
		t.Errorf("expected first customer ID 7, got %d", customers[0].ID)
	}
}

func TestGetCustomers_Search(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", DisplayName: "Alice Wang", Domain: "a.com"})
	db.Create(&models.User{ID: 2, Username: "bob", DisplayName: "Bob Li", Domain: "a.com"})
	db.Create(&models.User{ID: 3, Username: "charlie", DisplayName: "Alice Chen", Domain: "a.com"})

	scope := models.DataScope{Role: "platform_admin"}
	customers, total, err := svc.GetCustomers(scope, "alice", 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total 2, got %d", total)
	}
	if len(customers) != 2 {
		t.Errorf("expected 2 customers, got %d", len(customers))
	}
}

func TestGetCustomers_DataScopeFiltering(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "u1", Domain: "a.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "u2", Domain: "b.com", Channel: "ch1"})
	db.Create(&models.User{ID: 3, Username: "u3", Domain: "a.com", Channel: "ch2"})

	scope := models.DataScope{Role: "sales", Domain: "a.com", ChannelID: "ch1"}
	customers, total, err := svc.GetCustomers(scope, "", 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 {
		t.Errorf("expected total 1, got %d", total)
	}
	if len(customers) != 1 || customers[0].Username != "u1" {
		t.Errorf("expected customer u1, got %v", customers)
	}
}

func TestGetCustomers_BalanceConversion(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "u1", Domain: "a.com", Quota: 1000000, UsedQuota: 500000})

	scope := models.DataScope{Role: "platform_admin"}
	customers, _, err := svc.GetCustomers(scope, "", 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(customers) != 1 {
		t.Fatalf("expected 1 customer, got %d", len(customers))
	}
	// Balance = (1000000 - 500000) / 500000 = 1.0
	expected := 1.0
	if customers[0].Balance != expected {
		t.Errorf("expected balance %f, got %f", expected, customers[0].Balance)
	}
}

func TestGetCustomers_ExcludesSoftDeleted(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "active", Domain: "a.com"})
	db.Exec("INSERT INTO users (id, username, domain, deleted_at) VALUES (2, 'deleted', 'a.com', '2024-01-01')")

	scope := models.DataScope{Role: "platform_admin"}
	customers, total, err := svc.GetCustomers(scope, "", 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 {
		t.Errorf("expected total 1, got %d", total)
	}
	if len(customers) != 1 || customers[0].Username != "active" {
		t.Errorf("expected only active customer, got %v", customers)
	}
}

// --- GetCustomerDetail tests ---

func TestGetCustomerDetail_Success(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", DisplayName: "Alice", Domain: "a.com", Channel: "ch1", Quota: 2000000, UsedQuota: 500000})

	scope := models.DataScope{Role: "platform_admin"}
	detail, err := svc.GetCustomerDetail(scope, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if detail.Customer.ID != 1 {
		t.Errorf("expected customer ID 1, got %d", detail.Customer.ID)
	}
	if detail.Customer.Username != "alice" {
		t.Errorf("expected username alice, got %s", detail.Customer.Username)
	}
	// Balance = (2000000 - 500000) / 500000 = 3.0
	if detail.Customer.Balance != 3.0 {
		t.Errorf("expected balance 3.0, got %f", detail.Customer.Balance)
	}
	// TopUps/QuotaData/Logs should be nil (not populated)
	if detail.TopUps != nil {
		t.Errorf("expected nil TopUps, got %v", detail.TopUps)
	}
	if detail.QuotaData != nil {
		t.Errorf("expected nil QuotaData, got %v", detail.QuotaData)
	}
	if detail.Logs != nil {
		t.Errorf("expected nil Logs, got %v", detail.Logs)
	}
}

func TestGetCustomerDetail_NotFound(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	scope := models.DataScope{Role: "platform_admin"}
	_, err := svc.GetCustomerDetail(scope, 999)
	if err == nil {
		t.Fatal("expected error for non-existent customer")
	}
}

func TestGetCustomerDetail_OutOfScope(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "other.com", Channel: "ch1"})

	scope := models.DataScope{Role: "agent_admin", Domain: "a.com"}
	_, err := svc.GetCustomerDetail(scope, 1)
	if err == nil {
		t.Fatal("expected error for out-of-scope customer")
	}
}

func TestGetCustomerDetail_SoftDeleted(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Exec("INSERT INTO users (id, username, domain, deleted_at) VALUES (1, 'deleted', 'a.com', '2024-01-01')")

	scope := models.DataScope{Role: "platform_admin"}
	_, err := svc.GetCustomerDetail(scope, 1)
	if err == nil {
		t.Fatal("expected error for soft-deleted customer")
	}
}

// --- GetCustomerTopUps tests ---

func TestGetCustomerTopUps_Success(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "a.com"})
	now := time.Now()
	earlier := now.Add(-time.Hour)
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.5, CompleteTime: &earlier})
	db.Create(&models.TopUp{ID: 2, UserID: 1, Amount: 200.0, CompleteTime: &now})

	scope := models.DataScope{Role: "platform_admin"}
	topUps, total, err := svc.GetCustomerTopUps(scope, 1, 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total 2, got %d", total)
	}
	if len(topUps) != 2 {
		t.Fatalf("expected 2 top ups, got %d", len(topUps))
	}
	// Should be ordered by complete_time DESC, so newest first
	if topUps[0].Amount != 200.0 {
		t.Errorf("expected first amount 200.0, got %f", topUps[0].Amount)
	}
}

func TestGetCustomerTopUps_DefaultPagination(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "a.com"})

	scope := models.DataScope{Role: "platform_admin"}
	_, _, err := svc.GetCustomerTopUps(scope, 1, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error with default pagination: %v", err)
	}
}

func TestGetCustomerTopUps_CustomerOutOfScope(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "other.com"})
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.0})

	scope := models.DataScope{Role: "agent_admin", Domain: "a.com"}
	_, _, err := svc.GetCustomerTopUps(scope, 1, 1, 20)
	if err == nil {
		t.Fatal("expected error for out-of-scope customer")
	}
}

func TestGetCustomerTopUps_NoConversion(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "a.com"})
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 500000.0})

	scope := models.DataScope{Role: "platform_admin"}
	topUps, _, err := svc.GetCustomerTopUps(scope, 1, 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Amount should be used directly, no conversion (Req 8.3)
	if topUps[0].Amount != 500000.0 {
		t.Errorf("expected amount 500000.0 (no conversion), got %f", topUps[0].Amount)
	}
}

// --- GetCustomerQuotaData tests ---

func TestGetCustomerQuotaData_Success(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "a.com"})
	now := time.Now()
	earlier := now.Add(-time.Hour)
	db.Create(&models.QuotaData{ID: 1, UserID: 1, Quota: 1000000, CreatedAt: earlier})
	db.Create(&models.QuotaData{ID: 2, UserID: 1, Quota: 2500000, CreatedAt: now})

	scope := models.DataScope{Role: "platform_admin"}
	quotaData, total, err := svc.GetCustomerQuotaData(scope, 1, 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total 2, got %d", total)
	}
	if len(quotaData) != 2 {
		t.Fatalf("expected 2 quota data, got %d", len(quotaData))
	}
	// Should be ordered by created_at DESC, newest first
	// 2500000 / 500000 = 5.0
	if quotaData[0].Amount != 5.0 {
		t.Errorf("expected first amount 5.0, got %f", quotaData[0].Amount)
	}
	// 1000000 / 500000 = 2.0
	if quotaData[1].Amount != 2.0 {
		t.Errorf("expected second amount 2.0, got %f", quotaData[1].Amount)
	}
}

func TestGetCustomerQuotaData_CustomerOutOfScope(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "other.com"})

	scope := models.DataScope{Role: "agent_admin", Domain: "a.com"}
	_, _, err := svc.GetCustomerQuotaData(scope, 1, 1, 20)
	if err == nil {
		t.Fatal("expected error for out-of-scope customer")
	}
}

func TestGetCustomerQuotaData_Pagination(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "a.com"})
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= 5; i++ {
		db.Create(&models.QuotaData{ID: uint(i), UserID: 1, Quota: int64(i) * 500000, CreatedAt: base.Add(time.Duration(i) * time.Hour)})
	}

	scope := models.DataScope{Role: "platform_admin"}
	quotaData, total, err := svc.GetCustomerQuotaData(scope, 1, 1, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 5 {
		t.Errorf("expected total 5, got %d", total)
	}
	if len(quotaData) != 3 {
		t.Errorf("expected 3 items, got %d", len(quotaData))
	}
}

// --- GetCustomerLogs tests ---

func TestGetCustomerLogs_Success(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "a.com"})
	now := time.Now()
	earlier := now.Add(-time.Hour)
	db.Create(&models.Log{ID: 1, UserID: 1, CreatedAt: earlier, ModelName: "gpt-4", TokenName: "tok1", PromptTokens: 100, CompletionTokens: 50, Quota: 1000000, UseTime: 5, RequestID: "req1"})
	db.Create(&models.Log{ID: 2, UserID: 1, CreatedAt: now, ModelName: "gpt-3.5", TokenName: "tok2", PromptTokens: 200, CompletionTokens: 100, Quota: 500000, UseTime: 3, RequestID: "req2"})

	scope := models.DataScope{Role: "platform_admin"}
	logs, total, err := svc.GetCustomerLogs(scope, 1, 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total 2, got %d", total)
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(logs))
	}
	// Should be ordered by created_at DESC
	if logs[0].ModelName != "gpt-3.5" {
		t.Errorf("expected first log model gpt-3.5, got %s", logs[0].ModelName)
	}
	// Quota conversion: 500000 / 500000 = 1.0
	if logs[0].Quota != 1.0 {
		t.Errorf("expected quota 1.0, got %f", logs[0].Quota)
	}
	// 1000000 / 500000 = 2.0
	if logs[1].Quota != 2.0 {
		t.Errorf("expected quota 2.0, got %f", logs[1].Quota)
	}
}

func TestGetCustomerLogs_CustomerOutOfScope(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "other.com"})

	scope := models.DataScope{Role: "sales", Domain: "a.com", ChannelID: "ch1"}
	_, _, err := svc.GetCustomerLogs(scope, 1, 1, 20)
	if err == nil {
		t.Fatal("expected error for out-of-scope customer")
	}
}

func TestGetCustomerLogs_FieldMapping(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "alice", Domain: "a.com"})
	db.Create(&models.Log{
		ID: 1, UserID: 1, CreatedAt: time.Now(),
		ModelName: "claude-3", TokenName: "mytoken",
		PromptTokens: 150, CompletionTokens: 75,
		Quota: 2500000, UseTime: 10, RequestID: "req-abc",
	})

	scope := models.DataScope{Role: "platform_admin"}
	logs, _, err := svc.GetCustomerLogs(scope, 1, 1, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}
	log := logs[0]
	if log.ModelName != "claude-3" {
		t.Errorf("expected model claude-3, got %s", log.ModelName)
	}
	if log.TokenName != "mytoken" {
		t.Errorf("expected token mytoken, got %s", log.TokenName)
	}
	if log.PromptTokens != 150 {
		t.Errorf("expected prompt tokens 150, got %d", log.PromptTokens)
	}
	if log.CompletionTokens != 75 {
		t.Errorf("expected completion tokens 75, got %d", log.CompletionTokens)
	}
	// 2500000 / 500000 = 5.0
	if log.Quota != 5.0 {
		t.Errorf("expected quota 5.0, got %f", log.Quota)
	}
	if log.UseTime != 10 {
		t.Errorf("expected use time 10, got %d", log.UseTime)
	}
	if log.RequestID != "req-abc" {
		t.Errorf("expected request ID req-abc, got %s", log.RequestID)
	}
}

// setupTestDBFull creates a test DB with all tables including platform tables
func setupTestDBFull(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	if err := db.AutoMigrate(
		&models.Agent{}, &models.AgentUser{},
		&models.User{}, &models.TopUp{}, &models.QuotaData{}, &models.Log{},
	); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

// --- GetDashboardStats tests ---

func TestGetDashboardStats_PlatformAdmin_NoTimeFilter(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	// Create agents
	db.Create(&models.Agent{ID: 1, Name: "Agent1", Domain: "a.com", Status: 1})
	db.Create(&models.Agent{ID: 2, Name: "Agent2", Domain: "b.com", Status: 1})

	// Create sales users
	chA := "ch1"
	chB := "ch2"
	agentID1 := uint(1)
	agentID2 := uint(2)
	db.Create(&models.AgentUser{ID: 1, AgentID: &agentID1, Username: "s1", PasswordHash: "x", Role: "sales", ChannelID: &chA, Status: 1})
	db.Create(&models.AgentUser{ID: 2, AgentID: &agentID2, Username: "s2", PasswordHash: "x", Role: "sales", ChannelID: &chB, Status: 1})

	// Create customers
	db.Create(&models.User{ID: 1, Username: "c1", Domain: "a.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "c2", Domain: "b.com", Channel: "ch2"})

	// Create top-ups
	now := time.Now()
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.0, CompleteTime: &now})
	db.Create(&models.TopUp{ID: 2, UserID: 2, Amount: 200.0, CompleteTime: &now})

	// Create quota_data
	db.Create(&models.QuotaData{ID: 1, UserID: 1, Quota: 1000000, CreatedAt: now})
	db.Create(&models.QuotaData{ID: 2, UserID: 2, Quota: 2000000, CreatedAt: now})

	scope := models.DataScope{Role: "platform_admin"}
	stats, err := svc.GetDashboardStats(scope, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.AgentCount != 2 {
		t.Errorf("expected 2 agents, got %d", stats.AgentCount)
	}
	if stats.SalesCount != 2 {
		t.Errorf("expected 2 sales, got %d", stats.SalesCount)
	}
	if stats.CustomerCount != 2 {
		t.Errorf("expected 2 customers, got %d", stats.CustomerCount)
	}
	if stats.TotalTopUp != 300.0 {
		t.Errorf("expected total top-up 300.0, got %f", stats.TotalTopUp)
	}
	// (1000000 + 2000000) / 500000 = 6.0
	if stats.TotalConsume != 6.0 {
		t.Errorf("expected total consume 6.0, got %f", stats.TotalConsume)
	}
}

func TestGetDashboardStats_AgentAdmin(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	agentID := uint(1)
	ch := "ch1"
	db.Create(&models.Agent{ID: 1, Name: "Agent1", Domain: "a.com", Status: 1})
	db.Create(&models.AgentUser{ID: 1, AgentID: &agentID, Username: "s1", PasswordHash: "x", Role: "sales", ChannelID: &ch, Status: 1})

	db.Create(&models.User{ID: 1, Username: "c1", Domain: "a.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "c2", Domain: "b.com", Channel: "ch2"})

	now := time.Now()
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 50.0, CompleteTime: &now})
	db.Create(&models.TopUp{ID: 2, UserID: 2, Amount: 100.0, CompleteTime: &now})
	db.Create(&models.QuotaData{ID: 1, UserID: 1, Quota: 500000, CreatedAt: now})

	scope := models.DataScope{Role: "agent_admin", AgentID: 1, Domain: "a.com"}
	stats, err := svc.GetDashboardStats(scope, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.AgentCount != 0 {
		t.Errorf("agent_admin should have 0 agent count, got %d", stats.AgentCount)
	}
	if stats.SalesCount != 1 {
		t.Errorf("expected 1 sales, got %d", stats.SalesCount)
	}
	if stats.CustomerCount != 1 {
		t.Errorf("expected 1 customer, got %d", stats.CustomerCount)
	}
	if stats.TotalTopUp != 50.0 {
		t.Errorf("expected total top-up 50.0, got %f", stats.TotalTopUp)
	}
	if stats.TotalConsume != 1.0 {
		t.Errorf("expected total consume 1.0, got %f", stats.TotalConsume)
	}
}

func TestGetDashboardStats_Sales(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "c1", Domain: "a.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "c2", Domain: "a.com", Channel: "ch2"})

	now := time.Now()
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 75.0, CompleteTime: &now})
	db.Create(&models.TopUp{ID: 2, UserID: 2, Amount: 125.0, CompleteTime: &now})

	scope := models.DataScope{Role: "sales", Domain: "a.com", ChannelID: "ch1"}
	stats, err := svc.GetDashboardStats(scope, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.AgentCount != 0 {
		t.Errorf("sales should have 0 agent count, got %d", stats.AgentCount)
	}
	if stats.SalesCount != 0 {
		t.Errorf("sales should have 0 sales count, got %d", stats.SalesCount)
	}
	if stats.CustomerCount != 1 {
		t.Errorf("expected 1 customer, got %d", stats.CustomerCount)
	}
	if stats.TotalTopUp != 75.0 {
		t.Errorf("expected total top-up 75.0, got %f", stats.TotalTopUp)
	}
}

func TestGetDashboardStats_WithTimeFilter(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "c1", Domain: "a.com"})

	jan := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	mar := time.Date(2024, 3, 15, 10, 0, 0, 0, time.UTC)
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.0, CompleteTime: &jan})
	db.Create(&models.TopUp{ID: 2, UserID: 1, Amount: 200.0, CompleteTime: &mar})

	db.Create(&models.QuotaData{ID: 1, UserID: 1, Quota: 500000, CreatedAt: jan})
	db.Create(&models.QuotaData{ID: 2, UserID: 1, Quota: 1000000, CreatedAt: mar})

	scope := models.DataScope{Role: "platform_admin"}
	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 3, 31, 23, 59, 59, 0, time.UTC)
	stats, err := svc.GetDashboardStats(scope, &start, &end)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Only March top-up
	if stats.TotalTopUp != 200.0 {
		t.Errorf("expected total top-up 200.0, got %f", stats.TotalTopUp)
	}
	// Only March consumption: 1000000 / 500000 = 2.0
	if stats.TotalConsume != 2.0 {
		t.Errorf("expected total consume 2.0, got %f", stats.TotalConsume)
	}
	// Customer first top-up is in January, which is before the range
	if stats.CustomerCount != 0 {
		t.Errorf("expected 0 new customers in March (first top-up was Jan), got %d", stats.CustomerCount)
	}
}

func TestGetDashboardStats_PlatformAdmin_AgentFilter(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	db.Create(&models.Agent{ID: 1, Name: "Agent1", Domain: "a.com", Status: 1})
	db.Create(&models.Agent{ID: 2, Name: "Agent2", Domain: "b.com", Status: 1})

	db.Create(&models.User{ID: 1, Username: "c1", Domain: "a.com"})
	db.Create(&models.User{ID: 2, Username: "c2", Domain: "b.com"})

	now := time.Now()
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.0, CompleteTime: &now})
	db.Create(&models.TopUp{ID: 2, UserID: 2, Amount: 200.0, CompleteTime: &now})

	// Platform admin with agent-specific filter (Req 10.4)
	scope := models.DataScope{Role: "platform_admin", Domain: "a.com"}
	stats, err := svc.GetDashboardStats(scope, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.CustomerCount != 1 {
		t.Errorf("expected 1 customer for agent a.com, got %d", stats.CustomerCount)
	}
	if stats.TotalTopUp != 100.0 {
		t.Errorf("expected total top-up 100.0, got %f", stats.TotalTopUp)
	}
}

// --- GetTrendData tests ---

func TestGetTrendData_NilTimeRange(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	scope := models.DataScope{Role: "platform_admin"}
	trend, err := svc.GetTrendData(scope, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(trend.Dates) != 0 {
		t.Errorf("expected empty dates, got %v", trend.Dates)
	}
}

func TestGetTrendData_DailyAggregation(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "c1", Domain: "a.com"})
	db.Create(&models.User{ID: 2, Username: "c2", Domain: "a.com"})

	day1 := time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC)
	day2 := time.Date(2024, 3, 2, 14, 0, 0, 0, time.UTC)
	day2b := time.Date(2024, 3, 2, 16, 0, 0, 0, time.UTC)

	// Top-ups: day1=100, day2=150+50=200
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.0, CompleteTime: &day1})
	db.Create(&models.TopUp{ID: 2, UserID: 1, Amount: 150.0, CompleteTime: &day2})
	db.Create(&models.TopUp{ID: 3, UserID: 2, Amount: 50.0, CompleteTime: &day2b})

	// Consumption: day1=500000 (=1.0), day2=1000000 (=2.0)
	db.Create(&models.QuotaData{ID: 1, UserID: 1, Quota: 500000, CreatedAt: day1})
	db.Create(&models.QuotaData{ID: 2, UserID: 1, Quota: 1000000, CreatedAt: day2})

	scope := models.DataScope{Role: "platform_admin"}
	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 3, 3, 23, 59, 59, 0, time.UTC)
	trend, err := svc.GetTrendData(scope, &start, &end)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(trend.Dates) != 3 {
		t.Fatalf("expected 3 dates, got %d: %v", len(trend.Dates), trend.Dates)
	}
	if trend.Dates[0] != "2024-03-01" || trend.Dates[1] != "2024-03-02" || trend.Dates[2] != "2024-03-03" {
		t.Errorf("unexpected dates: %v", trend.Dates)
	}

	// Day 1 top-up: 100
	if trend.TopUps[0] != 100.0 {
		t.Errorf("expected day1 top-up 100.0, got %f", trend.TopUps[0])
	}
	// Day 2 top-up: 200
	if trend.TopUps[1] != 200.0 {
		t.Errorf("expected day2 top-up 200.0, got %f", trend.TopUps[1])
	}
	// Day 3 top-up: 0
	if trend.TopUps[2] != 0.0 {
		t.Errorf("expected day3 top-up 0.0, got %f", trend.TopUps[2])
	}

	// Day 1 consume: 1.0
	if trend.Consumes[0] != 1.0 {
		t.Errorf("expected day1 consume 1.0, got %f", trend.Consumes[0])
	}
	// Day 2 consume: 2.0
	if trend.Consumes[1] != 2.0 {
		t.Errorf("expected day2 consume 2.0, got %f", trend.Consumes[1])
	}

	// New customers: user1 first top-up on day1, user2 first top-up on day2
	if trend.NewCustomers[0] != 1 {
		t.Errorf("expected 1 new customer on day1, got %d", trend.NewCustomers[0])
	}
	if trend.NewCustomers[1] != 1 {
		t.Errorf("expected 1 new customer on day2, got %d", trend.NewCustomers[1])
	}
	if trend.NewCustomers[2] != 0 {
		t.Errorf("expected 0 new customers on day3, got %d", trend.NewCustomers[2])
	}
}

func TestGetTrendData_ScopeFiltering(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	db.Create(&models.User{ID: 1, Username: "c1", Domain: "a.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "c2", Domain: "b.com", Channel: "ch2"})

	day1 := time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC)
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.0, CompleteTime: &day1})
	db.Create(&models.TopUp{ID: 2, UserID: 2, Amount: 200.0, CompleteTime: &day1})

	scope := models.DataScope{Role: "agent_admin", Domain: "a.com"}
	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 3, 1, 23, 59, 59, 0, time.UTC)
	trend, err := svc.GetTrendData(scope, &start, &end)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(trend.Dates) != 1 {
		t.Fatalf("expected 1 date, got %d", len(trend.Dates))
	}
	// Only user1 (a.com) top-up should be counted
	if trend.TopUps[0] != 100.0 {
		t.Errorf("expected top-up 100.0 for a.com, got %f", trend.TopUps[0])
	}
}

// --- GetNewCustomerTime tests ---

func TestGetNewCustomerTime_WithTopUps(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	t1 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 3, 20, 14, 0, 0, 0, time.UTC)
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.0, CompleteTime: &t2})
	db.Create(&models.TopUp{ID: 2, UserID: 1, Amount: 50.0, CompleteTime: &t1})

	result, err := svc.GetNewCustomerTime(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil time")
	}
	if !result.Equal(t1) {
		t.Errorf("expected %v, got %v", t1, *result)
	}
}

func TestGetNewCustomerTime_NoTopUps(t *testing.T) {
	db := setupTestDB(t)
	svc := &DataService{DB: db}

	result, err := svc.GetNewCustomerTime(999)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Errorf("expected nil for user with no top-ups, got %v", result)
	}
}

// --- GetSalesPerformance tests ---

func TestGetSalesPerformance_Basic(t *testing.T) {
	db := setupTestDBFull(t)
	svc := &DataService{DB: db}

	db.Create(&models.Agent{ID: 1, Name: "Agent1", Domain: "a.com", Status: 1})
	agentID := uint(1)
	ch1 := "ch1"
	ch2 := "ch2"
	db.Create(&models.AgentUser{ID: 1, AgentID: &agentID, Username: "sales1", PasswordHash: "x", Role: "sales", ChannelID: &ch1, Status: 1})
	db.Create(&models.AgentUser{ID: 2, AgentID: &agentID, Username: "sales2", PasswordHash: "x", Role: "sales", ChannelID: &ch2, Status: 1})

	db.Create(&models.User{ID: 1, Username: "c1", Domain: "a.com", Channel: "ch1"})
	db.Create(&models.User{ID: 2, Username: "c2", Domain: "a.com", Channel: "ch1"})
	db.Create(&models.User{ID: 3, Username: "c3", Domain: "a.com", Channel: "ch2"})

	now := time.Now()
	db.Create(&models.TopUp{ID: 1, UserID: 1, Amount: 100.0, CompleteTime: &now})
	db.Create(&models.TopUp{ID: 2, UserID: 2, Amount: 50.0, CompleteTime: &now})
	db.Create(&models.TopUp{ID: 3, UserID: 3, Amount: 200.0, CompleteTime: &now})

	scope := models.DataScope{Role: "agent_admin", AgentID: 1, Domain: "a.com"}
	results, err := svc.GetSalesPerformance(scope, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 sales, got %d", len(results))
	}

	// Find sales1 (ch1): 2 customers, top-up 150
	var s1 *models.SalesPerformanceVO
	for i := range results {
		if results[i].ChannelID == "ch1" {
			s1 = &results[i]
			break
		}
	}
	if s1 == nil {
		t.Fatal("sales1 not found")
	}
	if s1.CustomerCount != 2 {
		t.Errorf("expected 2 customers for sales1, got %d", s1.CustomerCount)
	}
	if s1.TotalTopUp != 150.0 {
		t.Errorf("expected total top-up 150.0 for sales1, got %f", s1.TotalTopUp)
	}
}
