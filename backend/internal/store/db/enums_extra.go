package db

// PlayerDistributionStrategyROUNDROBIN is added by goose migration 00003.
// sqlc's catalog is built from CREATE TYPE in 00001_init.sql and does not
// see ALTER TYPE … ADD VALUE, so the constant is maintained here.
const PlayerDistributionStrategyROUNDROBIN PlayerDistributionStrategy = "ROUND_ROBIN"
