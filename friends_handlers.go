package main

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Send friend request
func sendFriendRequest(c *gin.Context) {
	requesterID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var req FriendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	// Find the user to send request to
	var addressee User
	if err := db.Where("username = ?", strings.ToLower(req.Username)).First(&addressee).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	// Check if trying to add themselves
	if addressee.ID == requesterID.(uint) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot send friend request to yourself"})
		return
	}

	// Check if friendship already exists
	var existingFriendship Friendship
	err := db.Where(
		"(requester_id = ? AND addressee_id = ?) OR (requester_id = ? AND addressee_id = ?)",
		requesterID, addressee.ID, addressee.ID, requesterID,
	).First(&existingFriendship).Error

	if err == nil {
		switch existingFriendship.Status {
		case "accepted":
			c.JSON(http.StatusConflict, gin.H{"error": "Already friends"})
			return
		case "pending":
			c.JSON(http.StatusConflict, gin.H{"error": "Friend request already sent"})
			return
		}
	}

	// Create friend request
	friendship := Friendship{
		RequesterID: requesterID.(uint),
		AddresseeID: addressee.ID,
		Status:      "pending",
	}

	if err := db.Create(&friendship).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send friend request"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Friend request sent successfully",
	})
}

// Get pending friend requests
func getPendingRequests(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var requests []FriendRequestResponse

	query := `
		SELECT f.id, f.requester_id, u.username, u.display_name, 
		       COALESCE(s.current_level, 1) as level, f.created_at
		FROM friendships f
		JOIN users u ON f.requester_id = u.id
		LEFT JOIN user_stats s ON u.id = s.user_id
		WHERE f.addressee_id = ? AND f.status = 'pending'
		ORDER BY f.created_at DESC
	`

	if err := db.Raw(query, userID).Scan(&requests).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch friend requests"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":  true,
		"requests": requests,
	})
}

// Accept friend request
func acceptFriendRequest(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	requestID := c.Param("id")

	// Update the friendship status
	result := db.Model(&Friendship{}).
		Where("id = ? AND addressee_id = ? AND status = 'pending'", requestID, userID).
		Update("status", "accepted")

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to accept friend request"})
		return
	}

	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Friend request not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Friend request accepted",
	})
}

// Decline friend request
func declineFriendRequest(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	requestID := c.Param("id")

	// Update the friendship status
	result := db.Model(&Friendship{}).
		Where("id = ? AND addressee_id = ? AND status = 'pending'", requestID, userID).
		Update("status", "declined")

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decline friend request"})
		return
	}

	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Friend request not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Friend request declined",
	})
}

// Get accepted friends
func getAcceptedFriends(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var friends []FriendResponse

	query := `
		SELECT u.id, u.username, u.display_name, 
		       COALESCE(s.current_level, 1) as level,
		       COALESCE(s.total_xp, 0) as total_xp,
		       COALESCE(s.current_quest_day, 1) as quest_day
		FROM users u
		LEFT JOIN user_stats s ON u.id = s.user_id
		WHERE u.id IN (
			SELECT CASE 
				WHEN requester_id = ? THEN addressee_id 
				ELSE requester_id 
			END
			FROM friendships 
			WHERE (requester_id = ? OR addressee_id = ?) 
			AND status = 'accepted'
		)
		ORDER BY u.username
	`

	if err := db.Raw(query, userID, userID, userID).Scan(&friends).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch friends"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"friends": friends,
	})
}

// Search users for friends
func searchUsersForFriends(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Search query is required"})
		return
	}

	var users []FriendResponse

	searchQuery := `
		SELECT u.id, u.username, u.display_name, 
		       COALESCE(s.current_level, 1) as level,
		       COALESCE(s.total_xp, 0) as total_xp,
		       COALESCE(s.current_quest_day, 1) as quest_day
		FROM users u
		LEFT JOIN user_stats s ON u.id = s.user_id
		WHERE u.id != ? 
		AND (u.username ILIKE ? OR u.display_name ILIKE ?)
		AND u.id NOT IN (
			SELECT CASE 
				WHEN requester_id = ? THEN addressee_id 
				ELSE requester_id 
			END
			FROM friendships 
			WHERE (requester_id = ? OR addressee_id = ?) 
			AND status IN ('accepted', 'pending')
		)
		ORDER BY u.username
		LIMIT 20
	`

	searchTerm := "%" + query + "%"
	if err := db.Raw(searchQuery, userID, searchTerm, searchTerm, userID, userID, userID).Scan(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to search users"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"users":   users,
	})
}

// Get friends leaderboard (ranked by level)
func getFriendsLeaderboard(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	var leaderboard []LeaderboardEntry

	query := `
		WITH friend_list AS (
			SELECT u.id, u.username, u.display_name, 
			       COALESCE(s.current_level, 1) as level,
			       COALESCE(s.total_xp, 0) as total_xp,
			       COALESCE(s.current_quest_day, 1) as quest_day
			FROM users u
			LEFT JOIN user_stats s ON u.id = s.user_id
			WHERE u.id IN (
				SELECT CASE 
					WHEN requester_id = ? THEN addressee_id 
					ELSE requester_id 
				END
				FROM friendships 
				WHERE (requester_id = ? OR addressee_id = ?) 
				AND status = 'accepted'
			)
			UNION ALL
			SELECT u.id, u.username, u.display_name, 
			       COALESCE(s.current_level, 1) as level,
			       COALESCE(s.total_xp, 0) as total_xp,
			       COALESCE(s.current_quest_day, 1) as quest_day
			FROM users u
			LEFT JOIN user_stats s ON u.id = s.user_id
			WHERE u.id = ?
		)
		SELECT id as user_id, username, display_name, level, total_xp, quest_day,
		       ROW_NUMBER() OVER (ORDER BY level DESC, total_xp DESC) as rank
		FROM friend_list
		ORDER BY rank
	`

	if err := db.Raw(query, userID, userID, userID, userID).Scan(&leaderboard).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch leaderboard"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"leaderboard": leaderboard,
	})
}
