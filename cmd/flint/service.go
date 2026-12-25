package main

import (
	"context"
	"net"
	"os"
	"strconv"
	"time"
)

// What a server needs from the machine it runs on.

func tell(text string) error {
	socket := os.Getenv("NOTIFY_SOCKET")
	if socket == "" {
		return nil
	}
	if socket[0] == '@' {
		socket = "\x00" + socket[1:]
	}
	line, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: socket, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer line.Close()
	_, err = line.Write([]byte(text))
	return err
}

// watchdog tells systemd that the program is ready, and then again and again that it still reaches its data. When that
// stops, systemd starts it anew. Started in any other way, the program has nobody to tell.
func watchdog(ctx context.Context, ready func(context.Context) error) {
	tell("READY=1")
	every, err := strconv.Atoi(os.Getenv("WATCHDOG_USEC"))
	if err != nil || every <= 0 {
		return
	}
	for tick := time.NewTicker(time.Duration(every) * time.Microsecond / 3); ; {
		select {
		case <-ctx.Done():
			tell("STOPPING=1")
			return
		case <-tick.C:
			asking, cancel := context.WithTimeout(ctx, 10*time.Second)
			if ready(asking) == nil {
				tell("WATCHDOG=1")
			}
			cancel()
		}
	}
}
