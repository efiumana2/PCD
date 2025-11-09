// =========================================================================
// Versine che usa i channel. Non ottimizzato nella distribuzione del carico
// =========================================================================
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"pcd/ProdConsChan/permits"
	"pcd/ProdConsChan/utils"
	"slices"
	"sync"
	"time"
)

func Log(msg string) {
	log.Println(msg)
}

func main() {

	// =========================================================================
	// Setup e Flags
	// =========================================================================

	var UserFiltered []string
	var FilterFile, Path string
	var numWorkers int
	var Debug bool

	flag.StringVar(&FilterFile, "FilterFile", "", "File with filters")
	flag.StringVar(&Path, "Path", "", "Path to scan")
	flag.IntVar(&numWorkers, "Workers", 20, "Num of workers")
	flag.BoolVar(&Debug, "Debug", false, "Debug mode")

	flag.Parse()

	if FilterFile != "" {
		if ret, err := utils.FileExists(FilterFile); ret == true {
			UserFiltered = utils.LoadFilter(FilterFile)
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

	// Ch: Canale bufferizzato per i path delle cartelle (Risultato)
	const channelCapacity = 1000
	ch := make(chan string, channelCapacity)

	var wg sync.WaitGroup

	numProducers := numWorkers
	numConsumers := numWorkers

	// =========================================================================
	// Avvio dei Producer
	// =========================================================================
	doneCh := make(chan struct{})

	wg.Add(1 + numConsumers) // 1 coordinatore + producers + consumers

	// Coordinatore Producer: Divide e avvia i sub-producer
	go func() {
		var subDirs []string

		defer wg.Done()
		if Debug {
			Log(fmt.Sprintf("Coordinatore: Inizio scansione di %s con %d producer", Path, numProducers))
		}
		// Trova sottodirectory radice per dividere il lavoro
		//subDirs = append(subDirs, Path)
		permits.GetFilePermissions(Path, UserFiltered)
		entries, err := os.ReadDir(Path)
		if err != nil {
			Log(fmt.Sprintf("Coordinatore: Errore lettura root %s: %v", Path, err))
			close(doneCh)
			return
		}

		for _, entry := range entries {
			if entry.IsDir() {
				subDirs = append(subDirs, filepath.Join(Path, entry.Name()))
			}
		}
		// Se non ci sono subdir, aggiungi il root stesso
		if len(subDirs) == 0 {
			subDirs = []string{Path}
		}

		if Debug {
			Log(fmt.Sprintf("Coordinatore: Trovate %d subdir", len(subDirs)))
		}
		// Limita numProducers al numero di subdir
		if len(subDirs) < numProducers {
			numProducers = len(subDirs)
		}

		var producerWg sync.WaitGroup
		producerWg.Add(numProducers)

		// Avvia i sub-producer, assegnando range di subdir
		for i := 0; i < numProducers; i++ {
			startIdx := (i * len(subDirs)) / numProducers
			endIdx := ((i + 1) * len(subDirs)) / numProducers
			go func(producerID int, start, end int) {
				defer producerWg.Done()
				if Debug {
					Log(fmt.Sprintf("Producer %d: Gestisco subdir da %d a %d", producerID, start, end))
				}
				for j := start; j < end; j++ {
					subDir := subDirs[j]
					// Scansione ricorsiva della subdir
					err := filepath.WalkDir(subDir, func(path string, info fs.DirEntry, err error) error {
						if err != nil {
							fmt.Printf("Producer %d: Errore accesso a %s: %v\n", producerID, path, err)
							return nil
						}
						if info.IsDir() {
							ch <- path
						}
						return nil
					})
					if err != nil {
						log.Printf("Producer %d: Errore scansione subdir %s: %v", producerID, subDir, err)
					}
				}
			}(i, startIdx, endIdx)
		}
		producerWg.Wait()
		if Debug {
			Log(fmt.Sprintf("Coordinatore: Tutti i producer hanno finito, chiudo doneCh"))
		}
		close(doneCh) // Segnala che tutti i producer hanno finito
	}()

	// =========================================================================
	// chiude il canale principale quando i producer finiscono
	// =========================================================================
	go func() {
		<-doneCh
		if Debug {
			Log(fmt.Sprintf("Chiusura canale principale"))
		}
		close(ch)
	}()

	// =========================================================================
	// Avvia i consumer
	// =========================================================================
	for i := 1; i <= numConsumers; i++ {
		go func(id int) {
			defer wg.Done()
			if Debug {
				Log(fmt.Sprintf("Consumer %d: Avviato", id))
			}
			count := 0
			for path := range ch {
				// Recupera info permessi
				permits.GetFilePermissions(path, UserFiltered)
				count++
			}
			if Debug {
				Log(fmt.Sprintf("Consumer %d: Elaborati %d path, terminato", id, count))
			}
		}(i)
	}

	// =========================================================================
	// Timeout di sicurezza
	// =========================================================================
	go func() {
		time.Sleep(30 * time.Minute)
		log.Println("Timeout: Forza uscita (debug)")
		os.Exit(1)
	}()

	wg.Wait()
	_, _ = fmt.Fprintf(os.Stderr, "Scansione completata.")
}
