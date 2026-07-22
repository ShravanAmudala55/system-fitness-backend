package main

import (
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// User model - matches your iOS User struct
type User struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	ProviderID  string    `json:"provider_id" gorm:"uniqueIndex;not null"`
	Provider    string    `json:"provider" gorm:"not null"`
	Email       string    `json:"email" gorm:"not null"`
	DisplayName string    `json:"display_name"`
	Username    *string   `json:"username" gorm:"uniqueIndex"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Request/Response structs
type AuthRequest struct {
	Provider    string `json:"provider" binding:"required"`
	Token       string `json:"token" binding:"required"`
	Email       string `json:"email" binding:"required"`
	DisplayName string `json:"display_name"`
}

type UserStats struct {
	ID     uint `json:"id" gorm:"primaryKey"`
	UserID uint `json:"user_id" gorm:"not null;index"`
	User   User `json:"user" gorm:"foreignKey:UserID"`

	// Exercise counters
	PushUps         int     `json:"push_ups" gorm:"default:0"`
	SitUps          int     `json:"sit_ups" gorm:"default:0"`
	Squats          int     `json:"squats" gorm:"default:0"`
	RunningDistance float64 `json:"running_distance" gorm:"default:0"`

	// XP system
	TotalXP      int `json:"total_xp" gorm:"default:0"`
	CurrentLevel int `json:"current_level" gorm:"default:1"`

	// Quest system
	CurrentQuestDay     int  `json:"current_quest_day" gorm:"default:1"`
	HasAcceptedToday    bool `json:"has_accepted_today" gorm:"default:false"`
	HasCompletedToday   bool `json:"has_completed_today" gorm:"default:false"`
	ConsecutiveFailures int  `json:"consecutive_failures" gorm:"default:0"`

	// Health data
	TodaySteps    int `json:"today_steps" gorm:"default:0"`
	TodayCalories int `json:"today_calories" gorm:"default:0"`

	UpdatedAt time.Time `json:"updated_at"`
}

type AuthResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	User    *User  `json:"user,omitempty"`
	Token   string `json:"token,omitempty"`
}

type UsernameRequest struct {
	Username string `json:"username" binding:"required"`
}

type UsernameCheckResponse struct {
	Available bool   `json:"available"`
	Message   string `json:"message"`
}

type Friendship struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	RequesterID uint      `json:"requester_id" gorm:"not null;index"`
	AddresseeID uint      `json:"addressee_id" gorm:"not null;index"`
	Status      string    `json:"status" gorm:"default:'pending'"` // "pending", "accepted", "declined"
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type FriendRequest struct {
	Username string `json:"username" binding:"required"`
}

type FriendRequestResponse struct {
	ID          uint   `json:"id"`
	RequesterID uint   `json:"requester_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Level       int    `json:"level"`
	CreatedAt   string `json:"created_at"`
}

type FriendResponse struct {
	ID          uint   `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Level       int    `json:"level"`
	TotalXP     int    `json:"total_xp"`
	QuestDay    int    `json:"quest_day"`
}

type LeaderboardEntry struct {
	UserID      uint   `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Level       int    `json:"level"`
	TotalXP     int    `json:"total_xp"`
	QuestDay    int    `json:"quest_day"`
	Rank        int    `json:"rank"`
}

// JWT Claims
type Claims struct {
	UserID     uint   `json:"user_id"`
	ProviderID string `json:"provider_id"`
	jwt.RegisteredClaims
}

// Global variables
var db *gorm.DB
var jwtSecret []byte

func main() {
	// Load environment variables
	err := godotenv.Load()
	if err != nil {
		log.Println("No .env file found, using system environment variables")
	}

	// Initialize database
	initDatabase()

	// Initialize JWT secret
	jwtSecret = []byte(getEnv("JWT_SECRET", "your-super-secret-jwt-key-change-this-in-production"))

	// Initialize Gin router
	router := gin.Default()

	// Add CORS middleware
	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"}, // In production, specify your iOS app
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"*"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Health check endpoint
	router.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "Fitness Quest API is running! 🚀",
			"version": "1.0.0",
		})
	})

	// API routes
	api := router.Group("/api")
	{
		// Authentication endpoints
		api.POST("/auth/apple", handleAppleAuth)
		api.POST("/auth/google", handleGoogleAuth)
		api.POST("/auth/demo", handleDemoAuth)

		// Username endpoints
		api.GET("/auth/username/check", checkUsernameAvailability)
		api.POST("/auth/username", authMiddleware(), setUsername)

		// User endpoints (protected)
		api.GET("/user/profile", authMiddleware(), getUserProfile)
		api.GET("/users/search", authMiddleware(), searchUsers)

		// User stats endpoints (KEEP ONLY ONE SET)
		api.GET("/user/stats", authMiddleware(), getUserStats)
		api.POST("/user/stats", authMiddleware(), updateUserStats)
		api.POST("/user/daily-summary", authMiddleware(), handleDailySummary)

		// Friends endpoints
		api.POST("/friends/request", authMiddleware(), sendFriendRequest)
		api.GET("/friends/requests", authMiddleware(), getPendingRequests)
		api.POST("/friends/accept/:id", authMiddleware(), acceptFriendRequest)
		api.POST("/friends/decline/:id", authMiddleware(), declineFriendRequest)
		api.GET("/friends", authMiddleware(), getAcceptedFriends)
		api.GET("/friends/search", authMiddleware(), searchUsersForFriends)
		api.GET("/friends/leaderboard", authMiddleware(), getFriendsLeaderboard)
	}

	// Start server
	port := getEnv("PORT", "8080")
	log.Printf("🚀 Server starting on port %s", port)
	log.Fatal(router.Run(":" + port))
}

func initDatabase() {
	databaseURL := getEnv("DATABASE_URL", "")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL environment variable is required")
	}

	var err error
	db, err = gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	// Auto-migrate the schema
	err = db.AutoMigrate(
		&User{},
		&UserStats{},
		&Friendship{},
	)
	if err != nil {
		log.Fatal("Failed to migrate database:", err)
	}

	log.Println("✅ Database connected and migrated")
}

// ⭐ NEW: Username validation function
func validateUsername(username string) (bool, string) {
	// Convert to lowercase for consistency
	username = strings.ToLower(strings.TrimSpace(username))

	// Check length
	if len(username) < 3 {
		return false, "Username must be at least 3 characters long"
	}
	if len(username) > 20 {
		return false, "Username must be no more than 20 characters long"
	}

	// Check allowed characters and format
	// Must start and end with letter/number, middle can have underscores
	usernamePattern := `^[a-z0-9]([a-z0-9_]*[a-z0-9])?$`
	matched, _ := regexp.MatchString(usernamePattern, username)
	if !matched {
		return false, "Username can only contain letters, numbers, and underscores. Must start and end with a letter or number"
	}

	// Check for consecutive underscores
	if strings.Contains(username, "__") {
		return false, "Username cannot contain consecutive underscores"
	}

	// Check for reserved words
	reservedWords := []string{
		"admin", "administrator", "api", "www", "mail", "support", "help",
		"info", "contact", "about", "blog", "news", "app", "mobile",
		"official", "staff", "team", "moderator", "root", "system",
		"fitness", "gym", "workout", "health", "trainer", "coach",
	}

	for _, reserved := range reservedWords {
		if username == reserved {
			return false, "This username is reserved and cannot be used"
		}
	}

	return true, ""
}

// Apple Sign-in handler
func handleAppleAuth(c *gin.Context) {
	var req AuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, AuthResponse{
			Success: false,
			Message: "Invalid request format",
		})
		return
	}

	// TODO: Verify Apple token here
	// For now, we trust the iOS client (since it's your own app)

	// Extract user ID from token or use a generated one
	providerID := req.Token[:20] // Use part of token as provider ID for now

	// Find or create user
	user, _, err := findOrCreateUser(providerID, req.Provider, req.Email, req.DisplayName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, AuthResponse{
			Success: false,
			Message: "Database error",
		})
		return
	}

	// Generate JWT token
	token, err := generateJWT(user.ID, user.ProviderID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, AuthResponse{
			Success: false,
			Message: "Failed to generate token",
		})
		return
	}

	message := "Login successful"

	c.JSON(http.StatusOK, AuthResponse{
		Success: true,
		Message: message,
		User:    user,
		Token:   token,
	})
}

// Google Sign-in handler (same logic as Apple)
func handleGoogleAuth(c *gin.Context) {
	var req AuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, AuthResponse{
			Success: false,
			Message: "Invalid request format",
		})
		return
	}

	// TODO: Verify Google token here
	providerID := req.Token[:20] // Use part of token as provider ID for now

	user, _, err := findOrCreateUser(providerID, req.Provider, req.Email, req.DisplayName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, AuthResponse{
			Success: false,
			Message: "Database error",
		})
		return
	}

	token, err := generateJWT(user.ID, user.ProviderID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, AuthResponse{
			Success: false,
			Message: "Failed to generate token",
		})
		return
	}

	message := "Login successful"

	c.JSON(http.StatusOK, AuthResponse{
		Success: true,
		Message: message,
		User:    user,
		Token:   token,
	})
}

// Demo auth handler (for your demo mode)
func handleDemoAuth(c *gin.Context) {
	var req AuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, AuthResponse{
			Success: false,
			Message: "Invalid request format",
		})
		return
	}

	// For demo mode, use the provider ID as-is
	user, _, err := findOrCreateUser(req.Token, req.Provider, req.Email, req.DisplayName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, AuthResponse{
			Success: false,
			Message: "Database error",
		})
		return
	}

	token, err := generateJWT(user.ID, user.ProviderID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, AuthResponse{
			Success: false,
			Message: "Failed to generate token",
		})
		return
	}

	c.JSON(http.StatusOK, AuthResponse{
		Success: true,
		Message: "Demo login successful",
		User:    user,
		Token:   token,
	})
}

// ⭐ UPDATED: Check username availability with validation
func checkUsernameAvailability(c *gin.Context) {
	username := c.Query("username")
	if username == "" {
		c.JSON(http.StatusBadRequest, UsernameCheckResponse{
			Available: false,
			Message:   "Username is required",
		})
		return
	}

	// ⭐ NEW: Validate username format
	isValid, validationMessage := validateUsername(username)
	if !isValid {
		c.JSON(http.StatusBadRequest, UsernameCheckResponse{
			Available: false,
			Message:   validationMessage,
		})
		return
	}

	// Convert to lowercase for database check
	username = strings.ToLower(username)

	// Check if username exists in database
	var count int64
	db.Model(&User{}).Where("username = ?", username).Count(&count)

	available := count == 0
	message := "Username is available"
	if !available {
		message = "Username is already taken"
	}

	c.JSON(http.StatusOK, UsernameCheckResponse{
		Available: available,
		Message:   message,
	})
}

// ⭐ UPDATED: Set username with validation
func setUsername(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var req UsernameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	// ⭐ NEW: Validate username format
	isValid, validationMessage := validateUsername(req.Username)
	if !isValid {
		c.JSON(http.StatusBadRequest, gin.H{"error": validationMessage})
		return
	}

	// Convert to lowercase for consistency
	username := strings.ToLower(req.Username)

	// Check if username is already taken by another user
	var count int64
	db.Model(&User{}).Where("username = ? AND id != ?", username, userID).Count(&count)
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "Username is already taken"})
		return
	}

	// Update user's username
	result := db.Model(&User{}).Where("id = ?", userID).Update("username", username)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update username"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":  true,
		"message":  "Username updated successfully",
		"username": username,
	})
}

// Get user profile (protected endpoint)
func getUserProfile(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var user User
	if err := db.First(&user, userID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"user":    user,
	})
}

// Search users (for future friends feature)
func searchUsers(c *gin.Context) {
	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Search query is required"})
		return
	}

	var users []User
	db.Where("username ILIKE ?", "%"+query+"%").
		Select("id", "username", "display_name", "provider").
		Limit(20).
		Find(&users)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"users":   users,
	})
}

// Helper functions

func findOrCreateUser(providerID, provider, email, displayName string) (*User, bool, error) {
	var user User
	err := db.Where("provider_id = ? AND provider = ?", providerID, provider).First(&user).Error

	if err == gorm.ErrRecordNotFound {
		// Create new user
		user = User{
			ProviderID:  providerID,
			Provider:    provider,
			Email:       email,
			DisplayName: displayName,
		}
		err = db.Create(&user).Error
		return &user, true, err
	}

	return &user, false, err
}

func generateJWT(userID uint, providerID string) (string, error) {
	claims := &Claims{
		UserID:     userID,
		ProviderID: providerID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header is required"})
			c.Abort()
			return
		}

		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		if tokenString == authHeader {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Bearer token is required"})
			c.Abort()
			return
		}

		claims := &Claims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return jwtSecret, nil
		})

		if err != nil || !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		c.Set("user_id", claims.UserID)
		c.Set("provider_id", claims.ProviderID)
		c.Next()
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
func getUserStats(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var stats UserStats
	if err := db.Where("user_id = ?", userID).First(&stats).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// Create default stats for new user
			stats = UserStats{UserID: userID.(uint)}
			db.Create(&stats)
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "stats": stats})
}

func updateUserStats(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var req UserStats
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	// Find existing record or create new one
	var existingStats UserStats
	result := db.Where("user_id = ?", userID).First(&existingStats)

	if result.Error == gorm.ErrRecordNotFound {
		// Create new record if none exists
		req.UserID = userID.(uint)
		req.UpdatedAt = time.Now()
		if err := db.Create(&req).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create stats"})
			return
		}
	} else if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		return
	} else {
		// Update existing record
		req.UpdatedAt = time.Now()
		if err := db.Model(&existingStats).Updates(&req).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update stats"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Stats updated"})
}

func handleDailySummary(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var summary struct {
		Date            time.Time `json:"date"`
		PushUps         int       `json:"push_ups"`
		SitUps          int       `json:"sit_ups"`
		Squats          int       `json:"squats"`
		RunningDistance float64   `json:"running_distance"`
		TotalXP         int       `json:"total_xp"`
		CurrentLevel    int       `json:"current_level"`
		QuestDay        int       `json:"quest_day"`
		QuestCompleted  bool      `json:"quest_completed"`
	}

	if err := c.ShouldBindJSON(&summary); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	// Update user stats with daily summary
	var stats UserStats
	result := db.Where("user_id = ?", userID).First(&stats)

	if result.Error == gorm.ErrRecordNotFound {
		stats = UserStats{UserID: userID.(uint)}
	}

	// Update with daily totals
	stats.PushUps = summary.PushUps
	stats.SitUps = summary.SitUps
	stats.Squats = summary.Squats
	stats.RunningDistance = summary.RunningDistance
	stats.TotalXP = summary.TotalXP
	stats.CurrentLevel = summary.CurrentLevel
	stats.CurrentQuestDay = summary.QuestDay
	stats.HasCompletedToday = summary.QuestCompleted
	stats.UpdatedAt = time.Now()

	if result.Error == gorm.ErrRecordNotFound {
		if err := db.Create(&stats).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create stats"})
			return
		}
	} else {
		if err := db.Save(&stats).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update stats"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Daily summary saved",
	})
}
