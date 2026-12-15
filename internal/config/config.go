package config

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"time"
	_ "time/tzdata"
)

type Config struct {
	DatabaseURL string
	HTTPAddr    string
	Location    *time.Location
}

func Load() (Config, error) {
	c := Config{DatabaseURL: os.Getenv("DATABASE_URL"), HTTPAddr: os.Getenv("HTTP_ADDR")}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	if c.HTTPAddr == "" {
		c.HTTPAddr = "127.0.0.1:8080"
	}
	if err := ValidateAddr(c.HTTPAddr); err != nil {
		return c, err
	}
	zone := os.Getenv("REPORT_TIMEZONE")
	if zone == "" {
		zone = "Asia/Jakarta"
	}
	var err error
	c.Location, err = time.LoadLocation(zone)
	if err != nil {
		return c, fmt.Errorf("REPORT_TIMEZONE is invalid")
	}
	return c, nil
}

// The unauthenticated CRUD milestone cannot be configured to listen publicly.
func ValidateAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR must be a loopback IP and port")
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() {
		return fmt.Errorf("HTTP_ADDR must use a literal loopback IP until OAuth is implemented")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("HTTP_ADDR must contain a port between 1 and 65535")
	}
	return nil
}
