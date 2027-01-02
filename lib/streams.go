package lib

import (
	"bufio"
	"io"

	"github.com/rs/zerolog"
)

func Stream(logger zerolog.Logger, r io.Reader, handle func(string)) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		handle(scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		logger.Err(err).Msg("stream read error")
		io.Copy(io.Discard, r)
	}
}
