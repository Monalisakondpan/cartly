package graph

import (
    "github.com/jackc/pgx/v5/pgxpool"
    
    "cartly/backend/internal/config"
    "cartly/backend/internal/email"
)

type Resolver struct {
    DB     *pgxpool.Pool
    Config *config.Config
    // Mailer sends emails; nil (as in tests) sends nothing.
    Mailer *email.Sender
}