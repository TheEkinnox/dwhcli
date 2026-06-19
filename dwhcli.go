package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
)

const LOG_PREFIX = "[Discord WebHook CLI] "

type Message struct {
	Content   string `json:"content,omitempty"`
	Username  string `json:"username,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Files     []string
}

func MakeMessage(content string, username string, avatarUrl string, files []string) (Message, error) {
	if content == "" && len(files) == 0 {
		return Message{}, fmt.Errorf("at least one of message content or files is required")
	}

	return Message{
		Content:   content,
		Username:  username,
		AvatarURL: avatarUrl,
		Files:     files,
	}, nil
}

type Config struct {
	Endpoints []string
	Message   Message
}

type ArrayFlags []string

func (flags *ArrayFlags) String() string {
	return fmt.Sprintf("%v", *flags)
}

func (flags *ArrayFlags) Set(value string) error {
	*flags = append(*flags, value)
	return nil
}

func printf(format string, a ...any) {
	fmt.Printf(LOG_PREFIX+format, a...)
}

func println(a ...any) {
	fmt.Print(LOG_PREFIX + fmt.Sprintln(a...))
}

func sendMessage(endpoint string, message Message) error {
	buf := &bytes.Buffer{}
	multipartWriter := multipart.NewWriter(buf)

	// Payload
	payload, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	payloadPart, err := multipartWriter.CreateFormField("payload_json")
	if err != nil {
		return fmt.Errorf("failed to create payload part: %w", err)
	}

	_, err = payloadPart.Write(payload)
	if err != nil {
		return fmt.Errorf("failed to write payload: %w", err)
	}

	// Files
	for i, filePath := range message.Files {
		file, err := os.Open(filePath)
		if err != nil {
			return fmt.Errorf("failed to open file %q: %w", filePath, err)
		}
		defer file.Close()

		part, err := multipartWriter.CreateFormFile(fmt.Sprintf("file[%d]", i), filepath.Base(filePath))
		if err != nil {
			return fmt.Errorf("failed to create form file for %q: %w", filePath, err)
		}

		_, err = io.Copy(part, file)
		if err != nil {
			return fmt.Errorf("failed to copy file content for %q: %w", filePath, err)
		}
	}

	//Request
	err = multipartWriter.Close()
	if err != nil {
		return fmt.Errorf("failed to close multipart writer: %w", err)
	}

	req, err := http.NewRequest("POST", endpoint, buf)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	req.Header.Set("Accept", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 && resp.StatusCode != 204 {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return fmt.Errorf("unexpected response status: %d (failed to read error body)", resp.StatusCode)
		}
		return fmt.Errorf("unexpected response status: %d (body: %s)", resp.StatusCode, body)
	}
	return nil
}

func loadEndpoints(filePath string, urls []string) ([]string, error) {
	endpoints := make([]string, 0, len(urls))
	endpoints = append(endpoints, urls...)

	if filePath != "" {
		file, err := os.Open(filePath)
		if err != nil {
			return nil, err
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			endpoints = append(endpoints, scanner.Text())
		}

		err = scanner.Err()
		if err != nil {
			return nil, err
		}
	}

	if len(endpoints) == 0 {
		return nil, fmt.Errorf("no endpoints provided")
	}

	return endpoints, nil
}

func printUsage() {
	fmt.Printf("Usage: %s [options] [webhook URLs]\n", os.Args[0])
	flag.PrintDefaults()
}

func loadConfig() (*Config, error) {
	flag.Usage = printUsage
	endpointsPathPtr := flag.String("e", "", "Path to the file containing Discord WebHook endpoints")
	contentPtr := flag.String("m", "", "Message content to send")
	contentPathPtr := flag.String("M", "", "Path to the file containing message content")
	avatarPtr := flag.String("a", "", "Avatar URL for the message")
	usernamePtr := flag.String("u", "", "Username to display for the message")

	var files ArrayFlags
	flag.Var(&files, "f", "Path to a file to attach (can be specified multiple times)")

	flag.Parse()

	endpoints, err := loadEndpoints(*endpointsPathPtr, flag.Args())
	if err != nil {
		return nil, err
	}

	content := *contentPtr
	if *contentPathPtr != "" {
		data, err := os.ReadFile(*contentPathPtr)
		if err != nil {
			return nil, fmt.Errorf("failed to read message content from \"%s\": %w", *contentPathPtr, err)
		}

		content += "\n" + string(data)
	}

	msg, err := MakeMessage(content, *usernamePtr, *avatarPtr, files)
	if err != nil {
		return nil, err
	}

	return &Config{
		Endpoints: endpoints,
		Message:   msg,
	}, nil
}

func main() {
	config, err := loadConfig()
	if err != nil {
		printf("Invalid config: %v\n", err)
		printUsage()
		return
	}

	for _, endpoint := range config.Endpoints {
		printf("Sending message to \"%s\"...\n", endpoint)
		err := sendMessage(endpoint, config.Message)
		if err != nil {
			printf("Failed to send message: %v\n", err)
		} else {
			println("Message sent successfully!")
		}
	}
}
