// Command instagram runs Instagram's stand-in, for running publicio from a checkout with no Meta
// app: connecting an account signs in at once as an invented one, and publishing fetches each
// picture as Instagram does and keeps the post in memory. See dev/README.md.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"publicio/internal/instagram/standin"
)

func main() {
	addr := flag.String("addr", ":80", "where to listen")
	pictures := flag.String("pictures", "", "where to fetch pictures from in place of the address publicio names")
	flag.Parse()
	s, err := standin.At(*addr)
	if err != nil {
		log.Fatal(err)
	}
	s.PicturesFrom = *pictures
	defer s.Close()
	fmt.Printf("Instagram's stand-in at %s, signing in as @%s\n", s.URL, standin.Username)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
}
