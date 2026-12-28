// Access to the guest serial port stays inside docker exec.
package main

import (
	"io"
	"log"
	"net"
	"os"
)

func main() {
	c, e := net.Dial("unix", "/tmp/console")
	if e != nil {
		log.Fatal(e)
	}
	defer c.Close()
	go io.Copy(c, os.Stdin)
	io.Copy(os.Stdout, c)
}
