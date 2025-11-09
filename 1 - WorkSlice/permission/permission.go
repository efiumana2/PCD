package permission

import (
	"fmt"
	"slices"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modAdvapi32               = syscall.NewLazyDLL("advapi32.dll")
	procGetNamedSecurityInfoW = modAdvapi32.NewProc("GetNamedSecurityInfoW")
)

// GetFilePermissions ottiene la DACL del file
func GetFilePermissions(filePath string, UserFiltered []string) {
	filePtr, err := syscall.UTF16PtrFromString(filePath)
	if err != nil {
		fmt.Println("Errore nella conversione del percorso:", err)
		return
	}

	var pSD *windows.SECURITY_DESCRIPTOR
	var pDACL *windows.ACL

	// Chiamata manuale alla API GetNamedSecurityInfoW
	ret, _, err := procGetNamedSecurityInfoW.Call(
		uintptr(unsafe.Pointer(filePtr)),           // Nome del file
		uintptr(windows.SE_FILE_OBJECT),            // Tipo di oggetto (File)
		uintptr(windows.DACL_SECURITY_INFORMATION), // Richiede la DACL
		0, 0, // Owner e Group non richiesti
		uintptr(unsafe.Pointer(&pDACL)), // Puntatore alla DACL
		0,                               // SACL non richiesto
		uintptr(unsafe.Pointer(&pSD)),   // Puntatore al descrittore di sicurezza
	)

	if ret != 0 {
		fmt.Println("Errore in GetNamedSecurityInfoW:", err)
		return
	}

	if pDACL == nil {
		fmt.Println("Nessuna DACL trovata (accesso non limitato)")
		return
	}

	// Itera sugli ACE della DACL
	aceCount := pDACL.AceCount
	//	fmt.Printf("Permessi per il file: %s\n", filePath)

	for i := uint16(0); i < aceCount; i++ {
		var aceHeader *windows.ACE_HEADER
		var allowedAce *windows.ACCESS_ALLOWED_ACE

		err := windows.GetAce(pDACL, uint32(i), &allowedAce) // (*unsafe.Pointer)(unsafe.Pointer(&aceHeader)))
		if err != nil {
			fmt.Println("Errore nel recupero dell'ACE:", err)
			continue
		}
		aceHeader = &allowedAce.Header
		if aceHeader.AceType == windows.ACCESS_ALLOWED_ACE_TYPE {
			allowedAce := (*windows.ACCESS_ALLOWED_ACE)(unsafe.Pointer(aceHeader))
			sid := (*windows.SID)(unsafe.Pointer(&allowedAce.SidStart))

			// Otteniamo il nome dell'utente/gruppo dal SID
			var upn string
			account, domain, _, err := sid.LookupAccount("")
			if err != nil {
				upn = sid.String()
			} else {
				upn = domain + "\\" + account
			}
			if !slices.Contains(UserFiltered, upn) {
				var permessi string
				permessi = DecodeAccessMask(uint32(allowedAce.Mask))
				if permessi != "" {
					fmt.Printf("\"%s\";\"%s\";\"%s\"\n", filePath, upn, permessi)
				}
			}
		}
	}
}

// DecodeAccessMask Decodifica i permessi nel formato standard di Windows
func DecodeAccessMask(accessMask uint32) string {
	/*
		if (accessMask & windows.FILE_READ_DATA) != 0 {
			fmt.Print("[Lettura]")
		}
		if (accessMask & windows.FILE_WRITE_DATA) != 0 {
			fmt.Print("[Scrittura] ")
		}
		if (accessMask & windows.FILE_APPEND_DATA) != 0 {
			fmt.Print("[Aggiunta] ")
		}
		if (accessMask & windows.FILE_EXECUTE) != 0 {
			fmt.Print("[Esecuzione] ")
		}
		if (accessMask & windows.DELETE) != 0 {
			fmt.Print("[Eliminazione] ")
		}
		if (accessMask & windows.READ_CONTROL) != 0 {
			fmt.Print("[Lettura ACL] ")
		}
		if (accessMask & windows.WRITE_DAC) != 0 {
			fmt.Print("[Modifica ACL] ")
		}
		if (accessMask & windows.WRITE_OWNER) != 0 {
			fmt.Print("[Cambio Proprietario] ")
		}
		if (accessMask & windows.GENERIC_ALL) != 0 {
			fmt.Print("[Full Control] ")
		}
		if (accessMask & windows.GENERIC_READ) != 0 {
			fmt.Print("[Lettura Generica] ")
		}
		if (accessMask & windows.GENERIC_WRITE) != 0 {
			fmt.Print("[Scrittura Generica] ")
		}
		if (accessMask & windows.GENERIC_EXECUTE) != 0 {
			fmt.Print("[Esecuzione Generica] ")
		}
	*/
	if accessMask&windows.DELETE != 0 &&
		accessMask&windows.READ_CONTROL != 0 &&
		accessMask&windows.WRITE_DAC != 0 &&
		accessMask&windows.WRITE_OWNER != 0 &&
		accessMask&windows.SYNCHRONIZE != 0 {
		return "Full Control"
	}

	if accessMask&windows.DELETE != 0 &&
		accessMask&windows.FILE_WRITE_DATA != 0 &&
		accessMask&windows.FILE_APPEND_DATA != 0 &&
		accessMask&windows.FILE_WRITE_EA != 0 &&
		accessMask&windows.FILE_WRITE_ATTRIBUTES != 0 &&
		accessMask&windows.READ_CONTROL != 0 {
		return "Modifica"
	}
	// Lettura & Esecuzione: Lettura + esecuzione file/cartella
	if accessMask&windows.FILE_READ_DATA != 0 &&
		accessMask&windows.FILE_EXECUTE != 0 &&
		accessMask&windows.READ_CONTROL != 0 {
		return "Lettura & Esecuzione"
	}

	// Lettura: Può solo leggere i file/cartelle
	if accessMask&windows.FILE_READ_DATA != 0 &&
		accessMask&windows.FILE_READ_EA != 0 &&
		accessMask&windows.FILE_READ_ATTRIBUTES != 0 &&
		accessMask&windows.READ_CONTROL != 0 {
		return "Lettura"
	}

	// Scrittura: può scrivere/modificare ma non cancellare
	if accessMask&windows.FILE_WRITE_DATA != 0 &&
		accessMask&windows.FILE_APPEND_DATA != 0 &&
		accessMask&windows.FILE_WRITE_EA != 0 &&
		accessMask&windows.FILE_WRITE_ATTRIBUTES != 0 &&
		accessMask&windows.READ_CONTROL != 0 {
		return "Scrittura"
	}
	return ""
	//fmt.Println("Permessi Personalizzati")
}
