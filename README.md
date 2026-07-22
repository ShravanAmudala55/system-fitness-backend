# System: Level Up — Backend API

A Go/PostgreSQL REST API powering **The System: Level Up**, an a computer vision-based fitness platform that gamifies real-world exercise through XP, levelling, quests, and social features. This repo contains an extracted portion of the backend source from a larger production system, shared here to showcase backend architecture and implementation.

> Full platform includes an iOS client and custom embedded hardware (ESP32-CAM + Raspberry Pi Zero 2W) for automated workout tracking — this repo covers the backend API layer.

## Overview

Built with [Gin](https://github.com/gin-gonic/gin) and [GORM](https://gorm.io/), the API handles authentication, user progression, and a full social/friends system with relational data modelling on PostgreSQL.

## Features

- **Multi-provider authentication** — Apple Sign-In, Google Sign-In, and a demo auth flow, all issuing JWTs via a shared middleware
- **Protected routes** — JWT-based `authMiddleware` guarding user-specific endpoints
- **XP & levelling system** — daily summary endpoint tracks exercise counts (push-ups, sit-ups, squats, running distance), converts activity into XP, and manages level progression
- **Quest tracking** — daily quest state (accepted/completed, consecutive failures) persisted per user
- **Social friends system** — request → accept/decline flow, with relationship state stored via a self-referential `Friendship` model
- **Leaderboard** — ranks a user's friend group by level and XP using a windowed SQL query (`ROW_NUMBER() OVER (...)`)
- **Username validation** — format rules, reserved-word filtering, and uniqueness checks before allowing a username claim

## Tech Stack

| Layer | Technology |
|---|---|
| Language | Go |
| Web framework | Gin |
| ORM | GORM |
| Database | PostgreSQL |
| Auth | JWT (golang-jwt/jwt) |
| Config | godotenv |

## Project Structure

```
.
├── main.go               # App entrypoint, models, auth handlers, middleware
├── friends_handlers.go   # Friend request, accept/decline, search, leaderboard handlers
├── go.mod
└── go.sum
```

## Key Endpoints

| Method | Route | Description |
|---|---|---|
| POST | `/api/auth/apple` | Apple Sign-In |
| POST | `/api/auth/google` | Google Sign-In |
| POST | `/api/auth/demo` | Demo authentication |
| GET | `/api/user/profile` | Get authenticated user's profile |
| POST | `/api/user/daily-summary` | Submit daily exercise summary, update XP/level |
| POST | `/api/friends/request` | Send a friend request by username |
| POST | `/api/friends/accept/:id` | Accept a pending friend request |
| GET | `/api/friends/leaderboard` | Ranked leaderboard among accepted friends |

## Running Locally

1. Clone the repo
2. Create a `.env` file with:
   ```
   DATABASE_URL=postgres://user:password@host:port/dbname
   JWT_SECRET=your-secret-key
   PORT=8080
   ```
3. Install dependencies and run:
   ```
   go mod download
   go run main.go friends_handlers.go
   ```

The server auto-migrates the schema (`User`, `UserStats`, `Friendship`) on startup.

## About

Built and maintained by [Shravan Amudala](https://github.com/ShravanAmudala55) as founder and lead engineer of The System: Level Up. The platform was awarded £2,500 in equity-free funding, including a Scottish Government Microfinance Grant (Converge Challenge, selected from 523 applications) and a Bright Red Sparks pitch competition win.
