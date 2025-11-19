package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

const (
	beta           = 3950.0   // Beta value of the 100K NTC 3950 thermistor
	r25            = 100000.0 // Resistance at 25°C (298.15K)
	seriesResistor = 3300.0   // Value of the series resistor in Ohms
	t0             = 298.15   // Reference temperature (25°C) in Kelvin
)

// Function to calculate the resistance of the thermistor at a given temperature (Celsius)
func resistanceAtTemperature(tempC float64) float64 {
	tempK := tempC + 273.15
	return r25 * math.Exp(beta*(1/tempK-1/t0))
}

// Function to calculate the actual temperature (Celsius) given a "perceived" temperature (Celsius)
// when a series resistor is used.
func actualTemperature(perceivedTempC float64) float64 {
	lnRatio := math.Log((resistanceAtTemperature(perceivedTempC) + seriesResistor) / r25)
	invActualTempK := (1 / t0) + (1 / beta) * lnRatio
	actualTempK := 1 / invActualTempK
	actualTempC := actualTempK - 273.15

	if actualTempC < 0.0 {
		return 0.0
	}

	return actualTempC
}

func main() {
	if len(os.Args) != 2 {
		fmt.Println("Usage: go run modify_gcode.go <input_gcode_file>")
		return
	}

	// Clean the input path to prevent basic path traversal issues
	inputFilename := filepath.Clean(os.Args[1])

	// Verify file exists and is not a directory (basic validation)
	info, err := os.Stat(inputFilename)
	if err != nil {
		fmt.Printf("Error stating input file: %q: %v\n", inputFilename, err)
		return
	}
	if info.IsDir() {
		fmt.Printf("Error: input file %q is a directory\n", inputFilename)
		return
	}

	inputFile, err := os.Open(inputFilename)
	if err != nil {
		fmt.Printf("Error opening input file %q: %v\n", inputFilename, err)
		return
	}
	defer func() {
		if err := inputFile.Close(); err != nil {
			fmt.Printf("Error closing input file %q: %v\n", inputFilename, err)
		}
	}()

	outputFile, err := os.CreateTemp("", "modified_gcode")
	if err != nil {
		fmt.Printf("Error creating temporary output file: %v\n", err)
		return
	}
	tempFileName := outputFile.Name()
	// Ensure temporary file is removed if the program crashes or fails before rename.
	// If rename succeeds, os.Remove will likely fail (file not found), which is harmless.
	defer func() {
		_ = os.Remove(tempFileName)
	}()

	// Ensure file is closed if we exit early.
	// We will also close it explicitly before rename.
	defer func() {
		_ = outputFile.Close()
	}()

	scanner := bufio.NewScanner(inputFile)
	writer := bufio.NewWriter(outputFile)

	// The previous regex `^...(\d+(\.\d+)?)` is generally safe because `\d+` is greedy but specific.
	// However, to be absolutely safe against ReDoS, we can be more restrictive if needed,
	// but Go's regexp engine (RE2) is guaranteed to be linear time, so ReDoS is actually NOT possible in Go's standard library.
	// Snyk might still flag complex regexes, but here they are simple.
	// We will stick with them but just double check the capturing groups.
	bedTempRegex := regexp.MustCompile(`^(M140 S)(\d+(?:\.\d+)?)(\s*;.*)?$`)
	bedTempWaitRegex := regexp.MustCompile(`^(M190 S)(\d+(?:\.\d+)?)(\s*;.*)?$`)

	for scanner.Scan() {
		line := scanner.Text()

		modified := false

		if matches := bedTempRegex.FindStringSubmatch(line); len(matches) > 1 {
			command := matches[1]
			tempStr := matches[2]
			comment := matches[3] // Changed from 4 to 3 because of non-capturing group change

			if tempStr != "" {
				perceivedTemp, err := strconv.ParseFloat(tempStr, 64)
				if err == nil {
					actualTemp := actualTemperature(perceivedTemp)
					modifiedLine := fmt.Sprintf("%s%.0f%s", command, actualTemp, comment)
					_, err := writer.WriteString(modifiedLine + "\n")
					if err != nil {
						fmt.Printf("Error writing to output file: %v\n", err)
						return
					}
					modified = true
				}
			}
		} else if matches := bedTempWaitRegex.FindStringSubmatch(line); len(matches) > 1 {
			command := matches[1]
			tempStr := matches[2]
			comment := matches[3] // Changed from 4 to 3 because of non-capturing group change

			if tempStr != "" {
				perceivedTemp, err := strconv.ParseFloat(tempStr, 64)
				if err == nil {
					actualTemp := actualTemperature(perceivedTemp)
					modifiedLine := fmt.Sprintf("%s%.0f%s", command, actualTemp, comment)
					_, err := writer.WriteString(modifiedLine + "\n")
					if err != nil {
						fmt.Printf("Error writing to output file: %v\n", err)
						return
					}
					modified = true
				}
			}
		}

		// If the line was not a modified bed temperature command, write it as is
		if !modified {
			_, err := writer.WriteString(line + "\n")
			if err != nil {
				fmt.Printf("Error writing to output file: %v\n", err)
				return
			}
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Printf("Error reading input file: %v\n", err)
		return
	}

	err = writer.Flush()
	if err != nil {
		fmt.Printf("Error flushing output buffer: %v\n", err)
		return
	}

	// Explicitly close the output file before renaming
	// This is important for Windows support
	err = outputFile.Close()
	if err != nil {
		fmt.Printf("Error closing output file: %v\n", err)
		return
	}

	// Replace the original file with the modified content
	err = os.Rename(tempFileName, inputFilename)
	if err != nil {
		fmt.Printf("Error renaming temporary file: %v\n", err)
		return
	}

	fmt.Printf("Successfully updated bed temperatures in %q while preserving comments.\n", inputFilename)
}
