// =========================================================================
// Versione con struttura a coda. Ottimizzato nella distribuzione del carico
// =========================================================================
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"pcd/ProdConsChMutex/permits"
	"pcd/ProdConsChMutex/utils"
	"slices"
	"sync"
	"time"
)

// UnboundedQueue ===============================
//
//	Coda concorrente illimitata
//
// ===============================
type UnboundedQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	queue  []string
	closed bool
}

func NewUnboundedQueue() *UnboundedQueue {
	q := &UnboundedQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *UnboundedQueue) Push(item string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.queue = append(q.queue, item)
	q.cond.Signal() // sveglia eventuali consumer in attesa
}

func (q *UnboundedQueue) Pop() (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.queue) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.queue) == 0 && q.closed {
		return "", false
	}
	item := q.queue[0]
	q.queue = q.queue[1:]
	return item, true
}

func (q *UnboundedQueue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
	q.cond.Broadcast()
}

func Log(msg string) {
	log.Println(msg)
}

func main() {

	// =========================================================================
	// Setup e Flags
	// =========================================================================

	var UserFiltered []string
	var producerWg sync.WaitGroup
	var consumerWg sync.WaitGroup
	var workWg sync.WaitGroup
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
	// Canale risultati
	const channelCapacity = 1000
	ch := make(chan string, channelCapacity)

	// Coda illimitata per le directory da scansionare
	dirsQueue := NewUnboundedQueue()

	numProducers := numWorkers
	numConsumers := numWorkers

	// Inserisci la cartella iniziale nella coda
	workWg.Add(1)
	dirsQueue.Push(Path)

	// =========================================================================
	// Avvio dei Producer
	// =========================================================================
	for i := 0; i < numProducers; i++ {
		producerWg.Add(1)
		go func(id int) {
			defer producerWg.Done()

			if Debug {
				Log(fmt.Sprintf("Producer %d", id))
			}
			for {
				dir, ok := dirsQueue.Pop()
				if !ok {
					break // coda chiusa
				}

				entries, err := os.ReadDir(dir)
				if err != nil {
					_, _ = fmt.Fprintf(os.Stderr, "Producer %d: errore lettura %s: %v\n", id, dir, err)
					workWg.Done()
					continue
				}
				ch <- dir // Aggiunge la directory elaborata al canale risultati
				for _, entry := range entries {
					if entry.IsDir() {
						workWg.Add(1)
						dirsQueue.Push(filepath.Join(dir, entry.Name()))
					}
				}

				workWg.Done()
			}

			if Debug {
				Log(fmt.Sprintf("Producer %d: terminato", id))
			}
		}(i)
	}

	// =========================================================================
	// Coordinatori di chiusura
	// =========================================================================
	go func() {
		workWg.Wait()
		if Debug {
			Log(fmt.Sprintf("Coordinatore: tutto il lavoro completato. Chiudo dirsQueue."))
		}
		//		fmt.Println(")
		dirsQueue.Close()
	}()

	go func() {
		producerWg.Wait()
		if Debug {
			Log(fmt.Sprintf("Coordinatore: tutti i producer hanno terminato. Chiudo ch."))
		}
		close(ch)
	}()

	// =========================================================================
	// Consumer
	// =========================================================================
	for i := 0; i < numConsumers; i++ {
		consumerWg.Add(1)
		go func(id int) {
			defer consumerWg.Done()
			for path := range ch {
				if Debug {
					Log(fmt.Sprintf("Consumer %d: elaboro %s\n", id, path))
				}
				permits.GetFilePermissions(path, UserFiltered)
			}
			if Debug {
				Log(fmt.Sprintf("Consumer %d: terminato\n", id))
			}
		}(i)
	}

	// =========================================================================
	// Timeout di sicurezza
	// =========================================================================
	go func() {
		time.Sleep(30 * time.Minute)
		log.Println("Timeout: uscita forzata (debug)")
		os.Exit(1)
	}()

	consumerWg.Wait()
	_, _ = fmt.Fprintf(os.Stderr, "Scansione completata.")
}
