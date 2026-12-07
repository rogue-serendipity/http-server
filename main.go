package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
)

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
			fmt.Println(string(buf[:n]))
			// As long as there is bytes, keep reading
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
		if strings.Contains(string(received), "\r\n\r\n") {
			// If we have received the full HTTP request, break
			break
		}
	}

	// Request Handling

	// Created Bad Request function to avoid code duplication, since we have multiple places where we send a 400 Bad Request response
	writebadRequest := func() {
		body := "Bad Request"
		response := fmt.Sprintf("HTTP/1.1 400 Bad Request\r\nContent-Type: text/plain\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
		_, err := conn.Write([]byte(response))
		if err != nil {
			log.Println("Write error:", err)
			return
		}
	}

	// Created OK Response function to avoid code duplication, since we have multiple places where we send a 200 OK response
	writeokResponse := func() {
		body := "Hello, World!"
		response := fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
		_, err := conn.Write([]byte(response))
		if err != nil {
			log.Println("Write error:", err)
			return
		}
	}

	// Parse Request Line

	requestLine := strings.Split(string(received), "\r\n")[0]
	// Get request line from the received data, which is the first line of the HTTP request
	requestParts := strings.Fields(requestLine)
	// Split the request line into its components: method, path, and version

	if len(requestParts) != 3 {
		// If the request line does not have exactly 3 parts, it is invalid
		writebadRequest()
		return
		// Send a 400 Bad Request response to the client

	}

	method, path, version := requestParts[0], requestParts[1], requestParts[2]
	log.Printf("Method: %s, Path: %s, Version: %s\n", method, path, version)

	// Parse Headers

	requestHeaders := make(map[string]string)
	// Create a map to hold the request headers
	for _, line := range strings.Split(string(received), "\r\n")[1:] {
		// Loop through the lines of the request, starting from the second line to parse headers
		if line == "" {
			break
		}
		// If we reach an empty line, we have reached the end of the headers
		headerParts := strings.SplitN(line, ":", 2)
		// split the header line into key and value, using ": " as the delimiter
		if len(headerParts) == 2 {
			key := strings.ToLower(headerParts[0])
			// Get the header key, convert it to lowercase for consistency
			value := strings.TrimSpace(headerParts[1])
			// Clean up the header value by trimming whitespace
			requestHeaders[key] = value
			log.Printf("Header: %s: %s\n", key, value)
		}
		// Store the header key-value pair in the map, move to the next pair
		if len(headerParts) != 2 {
			log.Printf("Skipping malformed header line: %s\n", line)
		}
		// If the header line is malformed, print a message and skip it
	}

	// Parse Request Body

	var requestBody []byte
	// Make a slice to hold the request body, but do not initialize it yet, because we don't know how much data will be sent

	headerEnd := strings.Index(string(received), "\r\n\r\n")
	// Find the end of the headers in the received data
	if headerEnd == -1 {
		log.Println("Malformed request: no header-body separator found")
		writebadRequest()
		return
	}

	contentLength := 0
	if value, ok := requestHeaders["content-length"]; ok {
		// value is a key in the requestHeaders map, ok is a boolean that indicates if the key was found
		contentLength, err = strconv.Atoi(value)
		// Get the content-length header value and convert it to an integer
		if err != nil {
			log.Println("Invalid Content-Length header:", value)
			writebadRequest()
			// If the content-length header is not present or invalid, assume no body
			return
		}
	}

	if contentLength < 0 {
		log.Println("Invalid Content-Length header: negative value")
		writebadRequest()
		return
	}

	const maxBodySize = 10 * 1024 * 1024 // 10 MB
	if contentLength > maxBodySize {
		log.Printf("Request body too large: %d bytes (max %d bytes)\n", contentLength, maxBodySize)
		writebadRequest()
		return
	}
	// If the content-length header is larger than the maximum allowed size, send a 400 Bad Request response to the client

	have := received[headerEnd+4:]
	// Get the data we have received so far after the headers, which is the start of the request body

	requestBody = make([]byte, contentLength)
	n := copy(requestBody, have)
	// Copy the data we have received so far into the requestBody slice
	if n < contentLength {
		_, err := io.ReadFull(conn, requestBody[n:])
		// Read the remaining data from the connection into the requestBody slice
		if err != nil {
			log.Println("Error reading request body:", err)
			writebadRequest()
			return
		}
	}

	log.Printf("Body: %q (%d bytes)", requestBody, len(requestBody))
	// Print the request body and its length

	// If the request line is valid, send a 200 OK response to the client
	writeokResponse()
	log.Printf("Sent 200 OK response to client\n")

}
