package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

func main() {
	var prompt string
	flag.StringVar(&prompt, "p", "", "Prompt to send to LLM")
	flag.Parse()

	if prompt == "" {
		panic("Prompt must not be empty")
	}

	apiKey := os.Getenv("OPENROUTER_API_KEY")
	baseUrl := os.Getenv("OPENROUTER_BASE_URL")
	if baseUrl == "" {
		baseUrl = "https://openrouter.ai/api/v1"
	}

	if apiKey == "" {
		panic("Env variable OPENROUTER_API_KEY not found")
	}

	var messages []openai.ChatCompletionMessageParamUnion = []openai.ChatCompletionMessageParamUnion{
		{
			OfUser: &openai.ChatCompletionUserMessageParam{
				Content: openai.ChatCompletionUserMessageParamContentUnion{
					OfString: openai.String(prompt),
				},
			},
		},
	}

	tools := []openai.ChatCompletionToolUnionParam{
		{
			OfFunction: &openai.ChatCompletionFunctionToolParam{
				Function: openai.FunctionDefinitionParam{
					Name:        "read_file",
					Description: openai.String("Read and return the contents of a file given its path"),
					Parameters: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"file_path": map[string]any{
								"type":        "string",
								"description": "The path to the file to read",
							},
						},
						"required": []string{"file_path"},
					},
				},
			},
		},
		{
			OfFunction: &openai.ChatCompletionFunctionToolParam{
				Function: openai.FunctionDefinitionParam{
					Name:        "Write",
					Description: openai.String("Write content to a file"),
					Parameters: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"file_path": map[string]any{
								"type":        "string",
								"description": "The path of the file to write to",
							},
							"content": map[string]any{
								"type":        "string",
								"description": "The content to write to the file",
							},
						},
						"required": []string{"file_path", "content"},
					},
				},
			},
		},
		{
			OfFunction: &openai.ChatCompletionFunctionToolParam{
				Function: openai.FunctionDefinitionParam{
					Name:        "Bash",
					Description: openai.String("Execute a shell command"),
					Parameters: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"command": map[string]any{
								"type":        "string",
								"description": "The command to execute",
							},
						},
						"required": []string{"command"},
					},
				},
			},
		},
	}

	client := openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(baseUrl))

	for {
		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model:    "anthropic/claude-haiku-4.5",
				Messages: messages,
				Tools:    tools,
			},
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}

		if len(resp.Choices) == 0 {
			panic("No choices in response")
		}

		messages = append(messages, resp.Choices[0].Message.ToParam())

		if len(resp.Choices[0].Message.ToolCalls) > 0 {
			for _, toolCall := range resp.Choices[0].Message.ToolCalls {
				content := handleToolCall(toolCall)
				messages = append(messages, openai.ChatCompletionMessageParamUnion{
					OfTool: &openai.ChatCompletionToolMessageParam{
						Content: openai.ChatCompletionToolMessageParamContentUnion{
							OfString: openai.String(content),
						},
						ToolCallID: toolCall.ID,
					},
				})
			}
		} else {
			fmt.Print(resp.Choices[0].Message.Content)
			break
		}
	}

	// You can use print statements as follows for debugging, they'll be visible when running tests.
	fmt.Fprintln(os.Stderr, "Logs from your program will appear here!")

}

func handleToolCall(toolCall openai.ChatCompletionMessageToolCallUnion) string {
	if toolCall.Type == "function" {
		if toolCall.Function.Name == "read_file" {

			var args map[string]any
			if err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args); err != nil {
				fmt.Fprintf(os.Stderr, "error unmarshalling tool call arguments: %v\n", err)
				os.Exit(1)
			}

			filePath := args["file_path"].(string)

			content, err := os.ReadFile(filePath)
			if err != nil {
				fmt.Fprintf(os.Stderr, "error reading file: %v\n", err)
				os.Exit(1)
			}
			return string(content)
		}
		if toolCall.Function.Name == "Write" {

			var args map[string]any
			if err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args); err != nil {
				fmt.Fprintf(os.Stderr, "error unmarshalling tool call arguments: %v\n", err)
				os.Exit(1)
			}

			filePath := args["file_path"].(string)
			content := args["content"].(string)

			if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
				fmt.Fprintf(os.Stderr, "error writing to file: %v\n", err)
				os.Exit(1)
			}
			return "File written successfully"
		}
		if toolCall.Function.Name == "Bash" {
			var args map[string]any
			if err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args); err != nil {
				fmt.Fprintf(os.Stderr, "error unmarshalling tool call arguments: %v\n", err)
				os.Exit(1)
			}

			command := args["command"].(string)

			output, err := executeCommand(command)
			if err != nil {
				fmt.Fprintf(os.Stderr, "error executing command: %v\n", err)
				os.Exit(1)
			}
			return output
		}
	}
	panic("Unknown tool call")
}

func executeCommand(command string) (string, error) {
	cmd := fmt.Sprintf("%s 2>&1", command) // Redirect stderr to stdout
	outputBytes, err := exec.Command("bash", "-c", cmd).Output()
	return string(outputBytes), err
}
