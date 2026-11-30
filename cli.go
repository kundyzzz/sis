package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func runCLI() {
	service := NewService(TextAnalyzer{})
	service.StartWorkers()
	defer service.Shutdown()

	scanner := bufio.NewScanner(os.Stdin)

	fmt.Println("Text Analyzer - Concurrent Processing")
	fmt.Println("Commands: status <id>, exit")

	for {
		fmt.Println("\nEnter text (empty line to submit, 'exit' to quit):")

		var lines []string

		for {
			if !scanner.Scan() {
				if err := scanner.Err(); err != nil {
					fmt.Println("Input error:", err)
				}
				return
			}

			line := scanner.Text()

			if len(lines) == 0 {
				command := strings.TrimSpace(line)

				if command == "exit" {
					fmt.Println("Goodbye!")
					return
				}

				if command == "status" ||
					strings.HasPrefix(command, "status ") {

					fields := strings.Fields(command)

					if len(fields) != 2 {
						fmt.Println("Usage: status <id>")
						break
					}

					id, err := strconv.Atoi(fields[1])
					if err != nil || id <= 0 {
						fmt.Println("Invalid task ID")
						break
					}

					task, err := service.GetTask(id)
					if err != nil {
						fmt.Println("Error:", err)
						break
					}

					fmt.Printf("Task ID: %d\n", task.ID)
					fmt.Printf("State: %s\n", task.State)

					if task.Result != nil {
						fmt.Printf("Result: %+v\n", *task.Result)
					}

					if task.Error != "" {
						fmt.Println("Error:", task.Error)
					}

					break
				}
			}

			if line == "" {
				break
			}

			lines = append(lines, line)
		}

		if len(lines) == 0 {
			continue
		}

		input := strings.Join(lines, "\n")

		task, err := service.CreateTask(input)
		if err != nil {
			fmt.Println("Error:", err)
			continue
		}

		if err := service.SubmitTask(task.ID); err != nil {
			fmt.Println("Error:", err)
			continue
		}

		fmt.Printf("Task submitted: ID=%d\n", task.ID)
		fmt.Printf(
			"Use 'status %d' to check the result.\n",
			task.ID,
		)
	}
}
