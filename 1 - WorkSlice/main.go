package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"pcd/WorkSlice/permission"
	"pcd/WorkSlice/utils"
	"slices"
	"sync"
)

var (
	wg            sync.WaitGroup
	mu            sync.Mutex // Mutex per proteggere l'accesso alla slice
	dirsToProcess []string   // Slice delle directory da elaborare
	UserFiltered  []string
	Debug         bool
)

func Log(msg string) {
	log.Println(msg)
}

func main() {

	var FilterFile, Path string
	var numWorkers int
	flag.StringVar(&FilterFile, "FilterFile", "", "File with filters")
	flag.StringVar(&Path, "Path", "", "Path to scan")
	flag.IntVar(&numWorkers, "Workers", 20, "Num of workers")
	flag.BoolVar(&Debug, "Debug", false, "Debug mode")

	flag.Parse()
	if FilterFile != "" {
		if ret, err := utils.FileExists(FilterFile); ret == true {
			utils.LoadFilter(FilterFile)
			if Debug {
				Log(fmt.Sprintf("Filter settato\nUtenti Filtrati:\n"))
				for _, v := range slices.All(UserFiltered) {
					Log(fmt.Sprintf("%s:\n", v))
				}
			}
		} else if err == "" {
			fmt.Println("File", FilterFile, "inesistente")
			os.Exit(1)
		} else {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	if Path == "" {
		fmt.Println("ERRORE: Path non settato")
		flag.PrintDefaults()
		os.Exit(1)
	}

	rootDir := Path

	// Inizializza la slice con le directory di primo livello
	/*mu.Lock()
	dirsToProcess = append(dirsToProcess, rootDir)
	mu.Unlock()*/
	permission.GetFilePermissions(rootDir, UserFiltered)
	// Inserisco nello slice le sottocartelle del primo livello per ottimizzare
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		fmt.Printf("Errore nella scansione di %s: %v\n", rootDir, err)
		return
	}
	for _, entry := range entries {
		fullPath := filepath.Join(rootDir, entry.Name())
		if entry.IsDir() { // Se è una directory, aggiungila alla slice
			permission.GetFilePermissions(fullPath, UserFiltered)
			mu.Lock()
			dirsToProcess = append(dirsToProcess, fullPath)
			mu.Unlock()
		}
	}

	// Avvia i worker
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go worker()
	}
	wg.Wait() // Attendere che tutti i worker abbiano terminato
	_, _ = fmt.Fprintf(os.Stderr, "Scansione completata.")
}

func worker() {
	defer wg.Done()
	for {
		dir, ok := getNextDir() // Prendi dallo slice una directory da elaborare
		if !ok {                // Non ci sono più directory da elaborare, esci
			return
		}
		processDir(dir) // Elabora la directory
	}
}

func getNextDir() (string, bool) {
	mu.Lock()
	defer mu.Unlock()
	if len(dirsToProcess) == 0 {
		return "", false
	} // Se non ci sono più directory da elaborare, restituisci false
	dir := dirsToProcess[0]           // Prendi la prima directory dalla slice
	dirsToProcess = dirsToProcess[1:] // Rimuovi la directory dalla slice
	return dir, true
}

func processDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Errore nella scansione di %s: %v\n", dir, err)
		return
	}
	for _, entry := range entries {
		fullPath := filepath.Join(dir, entry.Name())
		if entry.IsDir() { // Se è una directory, la aggiungo alla slice
			mu.Lock()
			dirsToProcess = append(dirsToProcess, fullPath)
			mu.Unlock()
			permission.GetFilePermissions(fullPath, UserFiltered)
		}
	}
}
