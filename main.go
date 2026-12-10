package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
)

const maxBodySize = 10 * 1024 * 1024 // 10 MB
// Created a constant for the maximum body size to avoid magic numbers in the code

// Created Bad Request function to avoid code duplication, since we have multiple places where we send a 400 Bad Request response
func writeBadRequest(conn net.Conn) {
	body := "Bad Request"
	response := fmt.Sprintf("HTTP/1.1 400 Bad Request\r\nContent-Type: text/plain\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	if _, err := conn.Write([]byte(response)); err != nil {
		log.Println("Write error:", err)
	}
}

// Created OK Response function to avoid code duplication, since we have multiple places where we send a 200 OK response
func writeOKResponse(conn net.Conn) {
	body := "Hello, World!"
	response := fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	if _, err := conn.Write([]byte(response)); err != nil {
		log.Println("Write error:", err)
	}
}

// Creating Request struct to hold the parsed request data
type Request struct {
	Method  string
	Path    string
	Version string
	Headers map[string]string
	Body    []byte
}

// Function to parse the request and return a Request struct
func parseRequest(received []byte) (*Request, int, error) {
	headerEnd := bytes.Index(received, []byte("\r\n\r\n"))
	// Find the end of the headers in the received data
	if headerEnd == -1 {
		return nil, 0, fmt.Errorf("malformed request: no header-body separator found")
	}

	lines := strings.Split(string(received[:headerEnd]), "\r\n")
	// lines[0] is the request line, lines[1:] are the headers; body handled separately

	requestParts := strings.Fields(lines[0])
	// Split the request line into its components: method, path, and version
	if len(requestParts) != 3 {
		return nil, 0, fmt.Errorf("malformed request: invalid request line: %s", lines[0])
	}

	// Parse headers into a map
	headers := make(map[string]string)
	for _, line := range lines[1:] {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			log.Printf("Skipping malformed header line: %s\n", line)
			continue
		}
		// Split the header line into key and value, using ":" as the delimiter
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(parts[1])
		headers[key] = value
	}

	// Return the parsed request, the index of the end of the headers, and nil error
	return &Request{
		Method:  requestParts[0],
		Path:    requestParts[1],
		Version: requestParts[2],
		Headers: headers,
	}, headerEnd + 4, nil
	// headerEnd + 4 is the index of the start of the body, which is after the "\r\n\r\n" sequence
	// & takes the address of the Request struct, returning a pointer to it
	// any field that is not set will be initialized to its zero value, which is nil for slices and maps
}

func readBody(conn net.Conn, req *Request, have []byte) error {
	// conn is the connection to the client, req is a pointer to the parsed request, have is the data we have received so far after the headers
	contentLength := 0
	if value, ok := req.Headers["content-length"]; ok {
		// we are finding the content-length header in the request headers map, if it exists, we will parse it as an integer
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("malformed request: invalid Content-Length header: %s", value)
		}
		contentLength = n
	}

	if contentLength < 0 || contentLength > maxBodySize {
		return fmt.Errorf("malformed request: invalid Content-Length header: %d", contentLength)
	}

	body := make([]byte, contentLength)
	n := copy(body, have)
	// Copy the data we have received so far into the body slice
	// copy so the body owns its memory and doesn't alias received
	if n < contentLength {
		_, err := io.ReadFull(conn, body[n:])
		// Read the remaining data from the connection into the body slice
		if err != nil {
			return fmt.Errorf("reading request body: %v", err)
		}
	}
	req.Body = body
	return nil
}

func main() {

	// Create a TCP listener on port 8080
	listener, err := net.Listen("tcp", ":8080")

	if err != nil {
		log.Fatal("Listen error:", err)
	}
	// Standard Go error check, if the port is in use, bail out

	defer listener.Close()
	// defer closes the listener when the function finishes running

	log.Println("Listening on port 8080...")
	// prints message so we know the server is running

	conn, err := listener.Accept()
	// accepts a connection, program waits here until a client connects
	if err != nil {
		log.Println("Accept error:", err)
		return
	}
	defer conn.Close()

	log.Println("Connected!")
	log.Println("Remote:", conn.RemoteAddr())
	// RemoteAddr() corresponds to IP address
	log.Println("Local:", conn.LocalAddr())
	// LocalAddr() corresponds to the port number

	// Create a buffer to hold incoming data from the client
	buf := make([]byte, 1024)

	var received []byte
	// we want to store the recieved data in a slice, but not initialize it yet, because we don't know how much data will be sent

	for {
		n, err := conn.Read(buf)
		// Read from the connection into the buffer
		if n > 0 {
			received = append(received, buf[:n]...)
			// Append the received bytes to the slice
		}
		if err != nil && err != io.EOF {
			log.Println("Read error:", err)
			// If there is an error, print it
			return
		}
		// Print error if it is not EOF
		if err == io.EOF {
			log.Println("Client closed the connection")
			// EOF indicates the client has closed the connection, matters for a client like nc where you manually close the connection
			break
		}
		if bytes.Contains(received, []byte("\r\n\r\n")) {
			// If we have received the full HTTP request, break
			break
		}
	}

	req, bodyStart, err := parseRequest(received)
	// Parse the request and get the index of the start of the body
	if err != nil {
		log.Println("Parse error:", err)
		writeBadRequest(conn)
		// If there is an error parsing the request, send a 400 Bad Request response
		return
	}

	if err := readBody(conn, req, received[bodyStart:]); err != nil {
		// Read the body of the request, passing in the data we have received after the headers
		// err is the idiomatic way to handle errors in Go, we check if err is not nil, and if so, we log the error and send a 400 Bad Request response
		log.Println("Read body error:", err)
		writeBadRequest(conn)
		return
	}

	log.Printf("%s %s %s, body: %q", req.Method, req.Path, req.Version, req.Body)
	// Log the request method, path, version, and body for debugging purposes
	writeOKResponse(conn)
	// Send a 200 OK response to the client if everything is successful

}
