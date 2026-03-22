package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"

	_ "github.com/go-sql-driver/mysql"
)

var db *sql.DB

// SleepRequest represents the incoming sleep log request
type SleepRequest struct {
	Name  string  `json:"name"`
	Hours float64 `json:"hours"`
}

// SleepResponse represents the analysis result
type SleepResponse struct {
	Name           string   `json:"name"`
	Hours          float64  `json:"hours"`
	Category       string   `json:"category"`
	SleepScore     int      `json:"sleep_score"`
	Description    string   `json:"description"`
	HealthImpact   string   `json:"health_impact"`
	Recommendation string   `json:"recommendation"`
	Tips           []string `json:"tips"`
}

func main() {
	// Connect to MySQL
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		log.Fatal("DB_URL environment variable is required (format: username:password@tcp(host:3306)/dbname)")
	}

	var err error
	db, err = sql.Open("mysql", dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	err = db.Ping()
	if err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}
	log.Println("Connected to MySQL database")

	// Create table if not exists
	createTable()

	// Routes
	http.HandleFunc("/", serveIndex)
	http.HandleFunc("/log-sleep", corsMiddleware(handleLogSleep))

	port := ":8080"
	log.Printf("Server running on http://localhost%s\n", port)
	log.Fatal(http.ListenAndServe(port, nil))
}

func createTable() {
	query := `CREATE TABLE IF NOT EXISTS sleep_logs (
		id INT AUTO_INCREMENT PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		hours FLOAT NOT NULL,
		category VARCHAR(100) NOT NULL,
		sleep_score INT NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	)`
	_, err := db.Exec(query)
	if err != nil {
		log.Fatalf("Failed to create table: %v", err)
	}
	log.Println("Table sleep_logs ready")
}

func corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next(w, r)
	}
}

func serveIndex(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "index.html")
}

func handleLogSleep(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SleepRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		http.Error(w, "Name is required", http.StatusBadRequest)
		return
	}
	if req.Hours < 0 || req.Hours > 24 {
		http.Error(w, "Hours must be between 0 and 24", http.StatusBadRequest)
		return
	}

	// Analyze sleep
	response := analyzeSleep(req)

	// Save to database
	_, err = db.Exec(
		"INSERT INTO sleep_logs (name, hours, category, sleep_score) VALUES (?, ?, ?, ?)",
		response.Name, response.Hours, response.Category, response.SleepScore,
	)
	if err != nil {
		log.Printf("Failed to save sleep log: %v", err)
		http.Error(w, "Failed to save data", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func calculateSleepScore(hours float64) int {
	optimal := 8.0
	diff := math.Abs(hours - optimal)

	// Score decreases as distance from optimal increases
	// Max score is 100 at exactly 8 hours
	// Score reaches 0 at 0 hours or 16+ hours from optimal
	score := 100.0 - (diff/optimal)*100.0

	// Clamp between 0 and 100
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}

	return int(math.Round(score))
}

func analyzeSleep(req SleepRequest) SleepResponse {
	response := SleepResponse{
		Name:       req.Name,
		Hours:      req.Hours,
		SleepScore: calculateSleepScore(req.Hours),
	}

	switch {
	case req.Hours < 7:
		response.Category = "Kurang Tidur"
		response.Description = fmt.Sprintf(
			"%s tidur selama %.1f jam, yang berada di bawah durasi tidur ideal (7-9 jam). "+
				"Kurang tidur secara konsisten dapat menyebabkan berbagai masalah kesehatan serius.",
			req.Name, req.Hours,
		)
		response.HealthImpact = "Kelelahan kronis, penurunan konsentrasi dan daya ingat, " +
			"melemahnya sistem imun tubuh, peningkatan risiko obesitas, diabetes, " +
			"penyakit jantung, serta gangguan mood seperti mudah marah dan depresi."
		response.Recommendation = "Segera perbaiki pola tidur Anda untuk menghindari dampak kesehatan jangka panjang. " +
			"Usahakan tidur minimal 7 jam setiap malam."

		if req.Hours < 4 {
			response.Tips = []string{
				"⚠️ Durasi tidur Anda sangat kurang dan berisiko tinggi terhadap kesehatan",
				"Konsultasikan dengan dokter jika kesulitan tidur berlangsung terus-menerus",
				"Hindari kafein dan layar elektronik minimal 2 jam sebelum tidur",
				"Coba teknik relaksasi seperti meditasi atau pernapasan dalam",
				"Buat jadwal tidur yang konsisten, termasuk di akhir pekan",
			}
		} else {
			response.Tips = []string{
				"Tetapkan jadwal tidur yang konsisten setiap hari",
				"Buat suasana kamar yang gelap, sejuk, dan tenang",
				"Hindari kafein setelah jam 2 siang",
				"Matikan gadget minimal 30 menit sebelum tidur",
				"Lakukan aktivitas fisik ringan di siang hari",
			}
		}

	case req.Hours >= 7 && req.Hours <= 9:
		response.Category = "Tidur Ideal"
		response.Description = fmt.Sprintf(
			"%s tidur selama %.1f jam, yang berada dalam rentang tidur ideal (7-9 jam). "+
				"Selamat! Durasi tidur Anda sudah optimal untuk menjaga kesehatan tubuh dan pikiran.",
			req.Name, req.Hours,
		)
		response.HealthImpact = "Peningkatan fokus dan konsentrasi, penguatan daya tahan tubuh, " +
			"regenerasi sel yang optimal, stabilitas emosi dan mood yang baik, " +
			"serta peningkatan kemampuan memori dan pemecahan masalah."
		response.Recommendation = "Pertahankan pola tidur yang sudah baik ini. " +
			"Konsistensi adalah kunci utama untuk mendapatkan manfaat tidur secara maksimal."
		response.Tips = []string{
			"✅ Pertahankan jadwal tidur yang sudah konsisten",
			"Pastikan kualitas tidur tetap baik dengan lingkungan yang nyaman",
			"Lanjutkan kebiasaan baik ini setiap hari termasuk akhir pekan",
			"Perhatikan juga kualitas tidur, bukan hanya durasi",
			"Jaga pola makan seimbang untuk mendukung kualitas tidur",
		}

	case req.Hours > 9:
		response.Category = "Terlalu Banyak Tidur"
		response.Description = fmt.Sprintf(
			"%s tidur selama %.1f jam, yang melebihi durasi tidur ideal (7-9 jam). "+
				"Tidur berlebihan secara rutin bisa menjadi tanda adanya masalah kesehatan yang perlu diperhatikan.",
			req.Name, req.Hours,
		)
		response.HealthImpact = "Peningkatan risiko penyakit kardiovaskular, potensi gangguan metabolisme, " +
			"rasa lesu dan kurang energi sepanjang hari, kemungkinan terkait depresi, " +
			"serta peningkatan risiko sakit kepala kronis."
		response.Recommendation = "Kurangi durasi tidur secara bertahap menuju rentang 7-9 jam. " +
			"Jika Anda merasa selalu mengantuk meski sudah tidur lama, konsultasikan dengan dokter."

		if req.Hours > 12 {
			response.Tips = []string{
				"⚠️ Durasi tidur Anda jauh melebihi batas normal",
				"Segera konsultasikan dengan dokter untuk pemeriksaan lebih lanjut",
				"Periksa kemungkinan kondisi seperti sleep apnea atau hipersomnia",
				"Pasang alarm untuk membatasi durasi tidur secara bertahap",
				"Tingkatkan aktivitas fisik di siang hari",
			}
		} else {
			response.Tips = []string{
				"Gunakan alarm untuk bangun pada waktu yang konsisten",
				"Tingkatkan aktivitas fisik untuk meningkatkan energi",
				"Kurangi waktu tidur 15-30 menit secara bertahap",
				"Hindari tidur siang yang terlalu lama (maksimal 20 menit)",
				"Pastikan paparan cahaya matahari yang cukup di pagi hari",
			}
		}
	}

	return response
}
