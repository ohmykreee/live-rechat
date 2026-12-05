package twitch

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/source"
)

type ircMessage struct {
	Tags     map[string]string
	Prefix   string
	Command  string
	Params   []string
	Trailing string
}

func (s *Source) runIRC(ctx context.Context, rt source.Runtime) error {
	client := s.client()
	auth := newAuth(s.cfg, rt, s.logger)
	if err := auth.ensure(ctx, client); err != nil {
		return err
	}
	if !auth.hasScope("chat:read") {
		return errors.New("the Twitch access token is missing the chat:read scope; regenerate it with that scope and reconnect")
	}
	_, accessToken, _, login := auth.current()
	if login == "" {
		return errors.New("cannot determine the Twitch account for the access token; use a valid user access token")
	}
	channel := channelLogin(s.cfg.Channel)
	if channel == "" {
		return errors.New("enter a Twitch channel before enabling Twitch")
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", ircAddress, &tls.Config{ServerName: "irc.chat.twitch.tv"})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cannot reach Twitch IRC on port 6697, check the network or firewall and try again")
	}
	defer conn.Close()

	var writeMu sync.Mutex
	write := func(line string) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err := conn.Write([]byte(line + "\r\n"))
		return err
	}
	closeDone := make(chan struct{})
	defer close(closeDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-closeDone:
		}
	}()

	if err := write("PASS oauth:" + accessToken); err != nil {
		return errors.New("cannot authenticate with Twitch IRC, try again later")
	}
	if err := write("NICK " + login); err != nil {
		return errors.New("cannot authenticate with Twitch IRC, try again later")
	}
	if err := write("CAP REQ :twitch.tv/tags twitch.tv/commands"); err != nil {
		return errors.New("cannot request Twitch IRC capabilities, try again later")
	}
	if err := write("JOIN #" + channel); err != nil {
		return errors.New("cannot join the Twitch channel, try again later")
	}
	rt.Connected(fmt.Sprintf("connected to Twitch #%s (IRC)", channel))
	s.logger.Info("twitch irc connected", "channel", channel, "login", login)

	reader := bufio.NewReaderSize(conn, 1<<20)
	seen := newSeenIDs(2000)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Minute))
		line, err := reader.ReadString('\n')
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if len(strings.TrimSpace(line)) == 0 {
				return errors.New("Twitch IRC connection lost, reconnecting")
			}
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		message := parseIRCLine(line)
		switch message.Command {
		case "PING":
			_ = write("PONG :" + message.Trailing)
		case "RECONNECT":
			return errors.New("Twitch IRC asked to reconnect")
		case "NOTICE":
			text := strings.ToLower(message.Trailing)
			if message.Tags["msg-id"] == "login_authentication_failed" || strings.Contains(text, "login authentication failed") {
				return errors.New("Twitch rejected the IRC login; check the access token and try again")
			}
		case "PRIVMSG", "USERNOTICE":
			if seen.add(message.Tags["id"]) {
				continue
			}
			for _, event := range ircEvents(message) {
				rt.Emit(event)
			}
		}
		if err != nil {
			return errors.New("Twitch IRC connection lost, reconnecting")
		}
	}
}

// parseIRCLine splits one CRLF-free IRCv3 line into tags, prefix, command,
// parameters and trailing text. Tag values are unescaped before use.
func parseIRCLine(line string) ircMessage {
	message := ircMessage{Tags: map[string]string{}}
	rest := line
	if strings.HasPrefix(rest, "@") {
		index := strings.IndexByte(rest, ' ')
		if index < 0 {
			return message
		}
		for _, pair := range strings.Split(rest[1:index], ";") {
			if pair == "" {
				continue
			}
			keyValue := strings.SplitN(pair, "=", 2)
			value := ""
			if len(keyValue) == 2 {
				value = unescapeTag(keyValue[1])
			}
			message.Tags[keyValue[0]] = value
		}
		rest = strings.TrimLeft(rest[index+1:], " ")
	}
	if strings.HasPrefix(rest, ":") {
		index := strings.IndexByte(rest, ' ')
		if index < 0 {
			return message
		}
		message.Prefix = rest[1:index]
		rest = strings.TrimLeft(rest[index+1:], " ")
	}
	index := strings.IndexByte(rest, ' ')
	if index < 0 {
		message.Command = rest
		return message
	}
	message.Command = rest[:index]
	rest = rest[index+1:]
	for len(rest) > 0 {
		if rest[0] == ':' {
			message.Trailing = rest[1:]
			break
		}
		index := strings.IndexByte(rest, ' ')
		if index < 0 {
			message.Params = append(message.Params, rest)
			break
		}
		if index == 0 {
			rest = strings.TrimLeft(rest, " ")
			continue
		}
		message.Params = append(message.Params, rest[:index])
		rest = strings.TrimLeft(rest[index+1:], " ")
	}
	return message
}

func unescapeTag(value string) string {
	if !strings.Contains(value, `\`) {
		return value
	}
	var builder strings.Builder
	for index := 0; index < len(value); index++ {
		if value[index] != '\\' {
			builder.WriteByte(value[index])
			continue
		}
		index++
		if index >= len(value) {
			break
		}
		switch value[index] {
		case 's':
			builder.WriteByte(' ')
		case ':':
			builder.WriteByte(';')
		case '\\':
			builder.WriteByte('\\')
		case 'r':
			builder.WriteByte('\r')
		case 'n':
			builder.WriteByte('\n')
		default:
			builder.WriteByte(value[index])
		}
	}
	return builder.String()
}

func nickFromPrefix(prefix string) string {
	if index := strings.IndexByte(prefix, '!'); index >= 0 {
		return prefix[:index]
	}
	return prefix
}
