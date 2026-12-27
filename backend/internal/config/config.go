package config

import (
	"os"
)

type Config struct{ DSN, Addr, Static string }

func Load() Config {
	c := Config{os.Getenv("MYSQL_DSN"), os.Getenv("LISTEN"), os.Getenv("STATIC_DIR")}
	if c.Addr == "" {
		c.Addr = "127.0.0.1:8090"
	}
	if c.Static == "" {
		c.Static = "../frontend/dist"
	}
	return c
}
