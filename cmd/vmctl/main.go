package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"text/tabwriter"
	"time"
)

var (
	apiURL = "http://localhost:8080"
)

func main() {
	if envURL := os.Getenv("MICROVM_API_URL"); envURL != "" {
		apiURL = envURL
	}

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	os.Args = os.Args[1:]

	switch command {
	case "create":
		cmdCreate()
	case "list":
		cmdList()
	case "get":
		cmdGet()
	case "start":
		cmdStart()
	case "stop":
		cmdStop()
	case "delete":
		cmdDelete()
	case "nodes":
		cmdNodes()
	case "images":
		cmdImages()
	case "metrics":
		cmdMetrics()
	case "health":
		cmdHealth()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: vmctl <command> [options]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  create   Create a new VM")
	fmt.Println("  list     List all VMs")
	fmt.Println("  get      Get VM details")
	fmt.Println("  start    Start a VM")
	fmt.Println("  stop     Stop a VM")
	fmt.Println("  delete   Delete a VM")
	fmt.Println("  nodes    List nodes")
	fmt.Println("  images   List images")
	fmt.Println("  metrics  Show metrics")
	fmt.Println("  health   Check API health")
}

func cmdCreate() {
	fs := flag.NewFlagSet("create", flag.ExitOnError)
	name := fs.String("name", "", "VM name")
	vcpus := fs.Int("vcpus", 1, "Number of vCPUs")
	memory := fs.Int("memory", 256, "Memory in MB")
	imageID := fs.String("image", "", "Image ID")
	fs.Parse(os.Args[1:])

	if *name == "" || *imageID == "" {
		fmt.Fprintln(os.Stderr, "name and image are required")
		os.Exit(1)
	}

	body := map[string]interface{}{
		"name":      *name,
		"vcpus":     *vcpus,
		"memory_mb": *memory,
		"image_id":  *imageID,
	}

	resp, err := doRequest("POST", "/api/v1/vms", body)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func cmdList() {
	resp, err := doRequest("GET", "/api/v1/vms", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	var result struct {
		VMs []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Status    string `json:"status"`
			IPAddress string `json:"ip_address"`
			CreatedAt string `json:"created_at"`
		} `json:"vms"`
		TotalCount int `json:"total_count"`
	}

	if err := json.Unmarshal(resp, &result); err != nil {
		printJSON(resp)
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tSTATUS\tIP\tCREATED")
	for _, vm := range result.VMs {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", vm.ID, vm.Name, vm.Status, vm.IPAddress, vm.CreatedAt)
	}
	w.Flush()
	fmt.Printf("\nTotal: %d\n", result.TotalCount)
}

func cmdGet() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: vmctl get <vm-id>")
		os.Exit(1)
	}
	resp, err := doRequest("GET", "/api/v1/vms/"+os.Args[1], nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func cmdStart() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: vmctl start <vm-id>")
		os.Exit(1)
	}
	resp, err := doRequest("POST", "/api/v1/vms/"+os.Args[1]+"/start", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func cmdStop() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: vmctl stop <vm-id>")
		os.Exit(1)
	}
	resp, err := doRequest("POST", "/api/v1/vms/"+os.Args[1]+"/stop", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func cmdDelete() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: vmctl delete <vm-id>")
		os.Exit(1)
	}
	resp, err := doRequest("DELETE", "/api/v1/vms/"+os.Args[1], nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func cmdNodes() {
	resp, err := doRequest("GET", "/api/v1/nodes", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func cmdImages() {
	resp, err := doRequest("GET", "/api/v1/images", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func cmdMetrics() {
	resp, err := doRequest("GET", "/api/v1/metrics", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func cmdHealth() {
	resp, err := doRequest("GET", "/api/v1/health", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func doRequest(method string, path string, body interface{}) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshaling request: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, apiURL+path, reqBody)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

func printJSON(data []byte) {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, data, "", "  "); err != nil {
		fmt.Println(string(data))
		return
	}
	fmt.Println(pretty.String())
}
