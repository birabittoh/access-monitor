package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/joho/godotenv"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SSHAccess struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Timestamp time.Time `gorm:"index:idx_unique_access,priority:1" json:"timestamp"`
	Method    string    `gorm:"index:idx_unique_access,priority:2" json:"method"`
	Username  string    `gorm:"index:idx_unique_access,priority:3" json:"username"`
	IP        string    `gorm:"index:idx_unique_access,priority:4" json:"ip"`
	CreatedAt time.Time `json:"created_at"`
}

var (
	db           *gorm.DB
	serverName   string
	telegramBot  string
	telegramChat string
	address      string
)

func init() {
	godotenv.Load()

	serverName = os.Getenv("SERVER_NAME")
	telegramBot = os.Getenv("TELEGRAM_BOT_TOKEN")
	telegramChat = os.Getenv("TELEGRAM_CHAT_ID")
	address = os.Getenv("ADDRESS")
	if address == "" {
		address = ":8080"
	}

	if serverName == "" || telegramBot == "" || telegramChat == "" {
		log.Fatal("SERVER_NAME, TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID must be set")
	}

	os.MkdirAll("data", os.ModePerm)

	var err error
	db, err = gorm.Open(sqlite.Open(filepath.Join("data", "accesses.db")), &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	if err := db.AutoMigrate(&SSHAccess{}); err != nil {
		log.Fatal("Failed to migrate database:", err)
	}
}

func runJournalctlCommand() (string, error) {
	// Prova prima senza sudo
	cmd := exec.Command("journalctl", "--no-pager")
	output, err := cmd.CombinedOutput()

	if err != nil {
		// Se fallisce, prova con sudo (funziona se configurato NOPASSWD)
		cmd = exec.Command("sudo", "journalctl", "--no-pager")
		output, err = cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("failed to run journalctl: %v", err)
		}
	}

	return string(output), nil
}

func parseSSHLog(line string) (*SSHAccess, error) {
	// Regex per catturare timestamp, metodo (password/publickey), username e IP
	re := regexp.MustCompile(`(\w+\s+\d+\s+\d+:\d+:\d+).*sshd.*Accepted\s+(password|publickey)\s+for\s+(\S+)\s+from\s+(\d+\.\d+\.\d+\.\d+)`)

	matches := re.FindStringSubmatch(line)
	if len(matches) < 5 {
		return nil, fmt.Errorf("line does not match SSH accepted pattern")
	}

	// Parse timestamp
	timestampStr := matches[1]
	currentYear := time.Now().Year()
	timestamp, err := time.Parse("Jan 2 15:04:05", timestampStr)
	if err != nil {
		return nil, err
	}
	timestamp = timestamp.AddDate(currentYear, 0, 0)

	return &SSHAccess{
		Timestamp: timestamp,
		Method:    matches[2],
		Username:  matches[3],
		IP:        matches[4],
	}, nil
}

func sendTelegramNotification(method, username, ip string) error {
	message := fmt.Sprintf("⚠️ <b>Warning! Access granted on %s</b>\n\n"+
		"<b>Method:</b> <code>%s</code>\n"+
		"<b>Username:</b> <code>%s</code>\n"+
		"<b>IP Address:</b> <code>%s</code>\n"+
		"<b>Time:</b> <code>%s</code>",
		serverName, method, username, ip, time.Now().Format("2006-01-02 15:04:05"))

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", telegramBot)

	payload := map[string]interface{}{
		"chat_id":    telegramChat,
		"text":       message,
		"parse_mode": "HTML",
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telegram API returned status %d", resp.StatusCode)
	}

	return nil
}

func isNewIP(ip string) bool {
	var count int64
	db.Model(&SSHAccess{}).Where("ip = ?", ip).Count(&count)
	return count == 0
}

func processLogs() error {
	output, err := runJournalctlCommand()
	if err != nil {
		return err
	}

	lines := strings.SplitSeq(output, "\n")

	for line := range lines {
		if !strings.Contains(line, "sshd") || !strings.Contains(line, "Accepted") {
			continue
		}

		access, err := parseSSHLog(line)
		if err != nil {
			continue
		}

		// Controlla se è un nuovo IP prima dell'insert
		newIP := isNewIP(access.IP)

		// Insert con ON CONFLICT DO NOTHING
		result := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "timestamp"}, {Name: "method"}, {Name: "username"}, {Name: "ip"}},
			DoNothing: true,
		}).Create(access)

		if result.Error != nil {
			log.Printf("Error inserting access: %v", result.Error)
			continue
		}

		// Se è stato inserito (RowsAffected > 0) e l'IP è nuovo, invia notifica
		if result.RowsAffected > 0 && newIP {
			log.Printf("New IP detected: %s (user: %s, method: %s)", access.IP, access.Username, access.Method)
			if err := sendTelegramNotification(access.Method, access.Username, access.IP); err != nil {
				log.Printf("Failed to send Telegram notification: %v", err)
			}
		}
	}

	return nil
}

func handleGetAccesses(w http.ResponseWriter, r *http.Request) {
	var accesses []SSHAccess

	query := db.Order("timestamp DESC")

	if limit := r.URL.Query().Get("limit"); limit != "" {
		query = query.Limit(100)
	}

	if err := query.Find(&accesses).Error; err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(accesses)
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func main() {
	// Process logs on startup
	log.Println("Processing SSH logs...")
	if err := processLogs(); err != nil {
		log.Printf("Error processing logs: %v", err)
	}

	// Start periodic monitoring
	ticker := time.NewTicker(5 * time.Minute)
	go func() {
		for range ticker.C {
			log.Println("Checking for new SSH accesses...")
			if err := processLogs(); err != nil {
				log.Printf("Error processing logs: %v", err)
			}
		}
	}()

	// Setup HTTP API
	http.HandleFunc("/api/accesses", handleGetAccesses)
	http.HandleFunc("/api/health", handleHealth)

	log.Println("Server starting on " + address)
	log.Fatal(http.ListenAndServe(address, nil))
}
