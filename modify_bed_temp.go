package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
)

const (
	beta        = 3950.0  // Beta value of the 100K NTC 3950 thermistor
	r25         = 100000.0 // Resistance at 25°C (298.15K)
	seriesResistor = 3300.0  // Value of the series resistor in Ohms
	t0          = 298.15  // Reference temperature (25°C) in Kelvin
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

	inputFilename := os.Args[1]

	inputFile, err := os.Open(inputFilename)
	if err != nil {
		fmt.Printf("Error opening input file: %v\n", err)
		return
	}
	defer inputFile.Close()

	outputFile, err := os.CreateTemp("", "modified_gcode")
	if err != nil {
		fmt.Printf("Error creating temporary output file: %v\n", err)
		return
	}
	defer os.Remove(outputFile.Name())
	defer outputFile.Close()

	scanner := bufio.NewScanner(inputFile)
	writer := bufio.NewWriter(outputFile)

	bedTempRegex := regexp.MustCompile(`^(M140 S)(\d+(\.\d+)?)(\s*;.*)?$`)
	bedTempWaitRegex := regexp.MustCompile(`^(M190 S)(\d+(\.\d+)?)(\s*;.*)?$`)

	for scanner.Scan() {
		line := scanner.Text()

		modified := false

		if matches := bedTempRegex.FindStringSubmatch(line); len(matches) > 1 {
			command := matches[1]
			tempStr := matches[2]
			comment := matches[4]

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
			comment := matches[4]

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

	// Replace the original file with the modified content
	err = os.Rename(outputFile.Name(), inputFilename)
	if err != nil {
		fmt.Printf("Error renaming temporary file: %v\n", err)
		return
	}

	fmt.Printf("Successfully updated bed temperatures in '%s' while preserving comments.\n", inputFilename)
}
