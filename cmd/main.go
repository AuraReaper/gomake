package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"
)

func main() {
	fmt.Println("Thanks for using gomake, will make sure you dont move to Makefile")
	time.Sleep(1 * time.Second)

	// flags definations
	fileName := flag.String("file", "gomake.yaml", "file path")

	flag.Parse()

	fmt.Println(*fileName)

	//error handling: input file should be yaml
	parseFile(fileName)
}

type Target string

type Task struct {
	Deps []Target `yaml:"deps"`
	Cmd  string   `yaml:"cmd"`
}

// parses file to gomake struct
func parseFile(file *string) {
	data, err := os.ReadFile(*file)
	if err != nil {
		log.Printf("error opening the file: %v", err)
		return
	}

	var Tasks map[Target]Task
	if err := yaml.Unmarshal(data, &Tasks); err != nil {
		log.Printf("error parsing the file: %V", err)
	}

	for target, task := range Tasks {
		fmt.Printf("Target: %s, Deps: %s, Cmd: %s\n", target, task.Deps, task.Cmd)
	}

	processFile(Tasks)
}

// temp function to test the working
func processFile(tasks map[Target]Task) error {
	var wg sync.WaitGroup
	for _, task := range tasks {
		if len(task.Deps) == 0 {
			wg.Add(1)
			go runCmd(task.Cmd, &wg)
		}
	}

	wg.Wait()
	return nil
}

func runCmd(cmd string, wg *sync.WaitGroup) {
	defer wg.Done()
	run := exec.CommandContext(context.Background(), "sh", "-c", cmd)
	output, err := run.CombinedOutput()
	if err != nil {
		log.Printf("error running the cmd: %s (%v)", cmd, err)
		return
	}

	fmt.Print(string(output))
}
