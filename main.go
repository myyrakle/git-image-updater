package main

import (
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

type ImageUpdate struct {
	ImageName string `json:"image_name" binding:"required"`
	NewTag    string `json:"new_tag" binding:"required"`
	GitRepo   string `json:"git_repo,omitempty"`
}

type KustomizeImage struct {
	Name    string `yaml:"name"`
	NewName string `yaml:"newName"`
	NewTag  string `yaml:"newTag"`
}

type Kustomization struct {
	Resources []string         `yaml:"resources"`
	Images    []KustomizeImage `yaml:"images"`
}

var (
	apiKey   = os.Getenv("API_KEY")
	gitRepo  = os.Getenv("GIT_REPO")
	gitUser  = os.Getenv("GIT_USER")
	gitEmail = os.Getenv("GIT_EMAIL")
	gitToken = os.Getenv("GIT_TOKEN")
)

func init() {
	// .env 파일 로드 (없어도 에러 무시)
	_ = godotenv.Load()

	// 환경변수 다시 로드
	apiKey = os.Getenv("API_KEY")
	gitRepo = os.Getenv("GIT_REPO")
	gitUser = os.Getenv("GIT_USER")
	gitEmail = os.Getenv("GIT_EMAIL")
	gitToken = os.Getenv("GIT_TOKEN")

	// 기본값 설정
	if apiKey == "" {
		apiKey = "your-secret-key-here"
	}
	if gitRepo == "" {
		gitRepo = "https://github.com/looko-corp/argocd-office.git"
	}
	if gitUser == "" {
		gitUser = "argocd-bot"
	}
	if gitEmail == "" {
		gitEmail = "bot@example.com"
	}
}

func runCommand(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("command failed: %s\noutput: %s", err, string(output))
	}
	return nil
}

func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if auth != "Bearer "+apiKey {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid API key"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func updateImage(c *gin.Context) {
	var req ImageUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 임시 디렉토리 생성
	tempDir, err := ioutil.TempDir("", "argocd-*")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create temp dir"})
		return
	}
	defer os.RemoveAll(tempDir)

	// Git clone
	repoURL := gitRepo
	if req.GitRepo != "" {
		repoURL = req.GitRepo
	}
	if gitToken != "" {
		repoURL = strings.Replace(repoURL, "https://", "https://"+gitToken+"@", 1)
	}

	if err := runCommand("", "git", "clone", repoURL, tempDir); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Git clone failed: %v", err)})
		return
	}

	// Git config
	if err := runCommand(tempDir, "git", "config", "user.name", gitUser); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to set git user"})
		return
	}
	if err := runCommand(tempDir, "git", "config", "user.email", gitEmail); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to set git email"})
		return
	}

	// kustomization.yaml 읽기
	kustomizationPath := filepath.Join(tempDir, "kustomization.yaml")
	data, err := ioutil.ReadFile(kustomizationPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read kustomization.yaml"})
		return
	}

	var kustomization Kustomization
	if err := yaml.Unmarshal(data, &kustomization); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to parse kustomization.yaml"})
		return
	}

	// 이미지 찾아서 업데이트
	updated := false
	for i := range kustomization.Images {
		if kustomization.Images[i].Name == req.ImageName {
			kustomization.Images[i].NewTag = req.NewTag
			updated = true
			break
		}
	}

	if !updated {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("Image '%s' not found", req.ImageName)})
		return
	}

	// YAML 쓰기
	updatedData, err := yaml.Marshal(&kustomization)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to marshal YAML"})
		return
	}

	if err := ioutil.WriteFile(kustomizationPath, updatedData, 0644); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to write kustomization.yaml"})
		return
	}

	// Git commit & push
	commitMsg := fmt.Sprintf("Update %s to %s", req.ImageName, req.NewTag)
	if err := runCommand(tempDir, "git", "add", "kustomization.yaml"); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Git add failed"})
		return
	}
	if err := runCommand(tempDir, "git", "commit", "-m", commitMsg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Git commit failed"})
		return
	}
	if err := runCommand(tempDir, "git", "push"); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Git push failed"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Updated %s to %s", req.ImageName, req.NewTag),
		"commit":  commitMsg,
	})
}

func main() {
	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	r.POST("/update-image", authMiddleware(), updateImage)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}

	log.Printf("Starting server on port %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
