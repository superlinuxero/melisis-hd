// highprotection.go implements the immediate defensive mode without shell access.
package main

import (
	"log"
	"net"
	"time"
)

type Shield struct {
	Connection net.Conn
	Logger     BanLogger
}

func (shield Shield) Activate() error {
	// Record one validated event, then close the connection without a shell.
	defer shield.Connection.Close()
	shield.Connection.SetDeadline(time.Now().Add(5 * time.Second))

	clientIP := IPAddress{Address: shield.Connection.RemoteAddr()}.ExtractIP()

	err := shield.Logger.RegisterBan(clientIP)
	if err != nil {
		shield.printError(err)
		return err
	}

	shield.printSuccess(clientIP)
	return nil
}

func (shield Shield) printError(err error) {
	log.Printf("ban event error: %v", err)
}

func (shield Shield) printSuccess(ip net.IP) {
	log.Printf("ban event recorded for IP: %s\n", ip)
}
