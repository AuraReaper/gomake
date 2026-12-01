package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"os/exec"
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

type Graph struct {
	Dependents map[Target][]Target
	InDegree   map[Target]int
}

func createGraph(tasks map[Target]Task) Graph {
	graph := Graph{
		Dependents: make(map[Target][]Target),
		InDegree:   make(map[Target]int),
	}

	for target, _ := range tasks {
		graph.InDegree[target] = 0
	}

	for target, task := range tasks {
		for _, deps := range task.Deps {
			graph.Dependents[deps] = append(graph.Dependents[deps], target)
			graph.InDegree[target]++
		}
	}

	return graph
}

func topologicalSort(graph Graph) ([]Target, error) {
	var queue []Target
	var result []Target

	// work on a copy so the original graph is untouched
	degree := make(map[Target]int, len(graph.InDegree))
	maps.Copy(degree, graph.InDegree)

	// 1. start with every node that has no deps
	for target, d := range degree {
		if d == 0 {
			queue = append(queue, target)
		}
	}

	// 2. BFS
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		result = append(result, curr)

		for _, dependent := range graph.Dependents[curr] {
			degree[dependent]--
			if degree[dependent] == 0 {
				queue = append(queue, dependent)
			}
		}
	}

	// 3. anything we couldn't process is on or behind a cycle
	if len(result) != len(graph.InDegree) {
		return nil, fmt.Errorf("cycle detected")
	}
	return result, nil
}

type Result struct {
	Target Target
	Err    error
}

// temp function to test the working
func processFile(tasks map[Target]Task) error {
	graph := createGraph(tasks)

	if _, err := topologicalSort(graph); err != nil {
		return err
	}

	// copy indegree so we dont mutate original
	remainingTasks := make(map[Target]int)
	for target, degree := range graph.InDegree {
		remainingTasks[target] = degree
	}

	// shared chan for updates
	done := make(chan Result)
	completed := 0

	start := func(target Target) {
		go func() {
			err := runCmd(tasks[target].Cmd)
			done <- Result{
				Target: target,
				Err:    err,
			}
		}()
	}

	//init: start tasks with indegree 0
	for target, degree := range remainingTasks {
		if degree == 0 {
			start(target)
		}
	}

	// coordinator/master loop
	for completed < len(tasks) {
		result := <-done
		completed++

		if result.Err != nil {
			return result.Err
		}

		// update indegrees
		for _, dependent := range graph.Dependents[result.Target] {
			remainingTasks[dependent]--

			// All dependencies completed: execute target.
			if remainingTasks[dependent] == 0 {
				start(dependent)
			}
		}
	}

	return nil
}

func runCmd(cmd string) error {
	run := exec.CommandContext(context.Background(), "sh", "-c", cmd)

	output, err := run.CombinedOutput()
	if err != nil {
		return fmt.Errorf("error running the cmd: %s (%v)", cmd, err)
	}

	fmt.Print(string(output))
	return nil
}
