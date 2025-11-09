package utils

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"os"
)

func LoadFilter(filename string) []string {
	var UserFiltered []string
	file, err := os.Open(filename)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		// La funzione Close() viene chiamata solo alla fine di processFile
		closeErr := file.Close()

		if closeErr != nil {
			fmt.Printf("AVVISO: Errore durante la chiusura del file %s: %v\n", filename, closeErr)
		}
	}()
	scanner := bufio.NewScanner(file)
	// optionally, resize scanner's capacity for lines over 64K, see next example
	for scanner.Scan() {
		UserFiltered = append(UserFiltered, scanner.Text())
		// fmt.Println(scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		log.Fatal(err)
	}
	return UserFiltered
}

func FileExists(filename string) (bool, string) {
	if _, err := os.Stat(filename); err == nil {
		return true, ""
	} else if errors.Is(err, os.ErrNotExist) {
		return false, ""
	} else {
		return false, err.Error()
	}
}
