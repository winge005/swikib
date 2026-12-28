package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"swiki/helpers"
	"swiki/persistencelocal"
	"sync"
	"time"
)

const mobileAppPackage = "com.swiki.mobile"

type MobileDeployResult struct {
	Device    string `json:"device"`
	App       string `json:"app"`
	Apk       string `json:"apk"`
	Database  string `json:"database"`
	Directory string `json:"directory"`
}

var mobileDeployLock sync.Mutex

func DeployMobileHandler(w http.ResponseWriter, r *http.Request) {
	handleMobileDeploy(w, r, "deploy-mobile", "mobile deploy", runMobileDeploy)
}

func UpdateMobileDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	handleMobileDeploy(w, r, "update-mobile-db", "mobile database update", runMobileDatabaseUpdate)
}

func handleMobileDeploy(w http.ResponseWriter, r *http.Request, action string, label string, run func() (MobileDeployResult, error)) {
	if r.Method == http.MethodOptions {
		_, _ = w.Write([]byte("allowed"))
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "only POST allowed", http.StatusMethodNotAllowed)
		return
	}

	if !mobileDeployLock.TryLock() {
		http.Error(w, "Er loopt al een deploy", http.StatusConflict)
		return
	}
	defer mobileDeployLock.Unlock()

	if !persistencelocal.TryStartProgress(action) {
		http.Error(w, "Er loopt al een proces", http.StatusConflict)
		return
	}

	result, err := run()
	if err != nil {
		persistencelocal.FinishProgress(err)
		log.Printf("%s failed: %v", label, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	persistencelocal.FinishProgress(nil)

	responseJson, err := json.Marshal(result)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	helpers.WriteResponse(w, string(responseJson))
}

func runMobileDeploy() (result MobileDeployResult, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("deploy mislukt: %v", rec)
		}
	}()

	persistencelocal.SetProgress(1, "Laatste mobiele export zoeken...")

	exportDir, dbPath, err := findLatestMobileExport()
	if err != nil {
		return result, err
	}

	adbPath, err := findAdb()
	if err != nil {
		return result, err
	}

	persistencelocal.SetProgress(3, "Android-toestel zoeken...")

	serial, err := findAndroidDevice(adbPath)
	if err != nil {
		return result, err
	}

	androidDir, err := findAndroidProjectDir()
	if err != nil {
		return result, err
	}

	persistencelocal.SetProgress(8, "Android-app bouwen...")

	apkPath, err := ensureAndroidApk(androidDir)
	if err != nil {
		return result, err
	}

	persistencelocal.SetProgress(60, "App installeren op toestel...")

	installOut, err := runAdb(adbPath, serial, 3*time.Minute, "install", "-r", apkPath)
	if err != nil {
		return result, err
	}
	if strings.Contains(strings.ToLower(installOut), "failure") {
		return result, fmt.Errorf("app installeren mislukt: %s", strings.TrimSpace(installOut))
	}

	persistencelocal.SetProgress(80, "Database naar toestel kopiëren...")
	if err := pushMobileDatabase(adbPath, serial, dbPath); err != nil {
		return result, err
	}

	persistencelocal.SetProgress(95, "App gestart")

	return MobileDeployResult{
		Device:    serial,
		App:       mobileAppPackage,
		Apk:       filepath.ToSlash(apkPath),
		Database:  filepath.ToSlash(dbPath),
		Directory: exportDir,
	}, nil
}

func runMobileDatabaseUpdate() (result MobileDeployResult, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("database-update mislukt: %v", rec)
		}
	}()

	persistencelocal.SetProgress(5, "Laatste mobiele export zoeken...")
	exportDir, dbPath, err := findLatestMobileExport()
	if err != nil {
		return result, err
	}

	adbPath, err := findAdb()
	if err != nil {
		return result, err
	}

	persistencelocal.SetProgress(15, "Android-toestel zoeken...")
	serial, err := findAndroidDevice(adbPath)
	if err != nil {
		return result, err
	}

	persistencelocal.SetProgress(30, "Controleren of de app is geïnstalleerd...")
	installed, err := isMobileAppInstalled(adbPath, serial)
	if err != nil {
		return result, err
	}
	if !installed {
		return result, errors.New("Android-app is nog niet geïnstalleerd; gebruik eerst Deploy to mobile")
	}

	persistencelocal.SetProgress(50, "Database naar toestel kopiëren...")
	if err := pushMobileDatabase(adbPath, serial, dbPath); err != nil {
		return result, err
	}

	persistencelocal.SetProgress(95, "Database bijgewerkt en app gestart")

	return MobileDeployResult{
		Device:    serial,
		App:       mobileAppPackage,
		Database:  filepath.ToSlash(dbPath),
		Directory: exportDir,
	}, nil
}

func isMobileAppInstalled(adbPath string, serial string) (bool, error) {
	output, err := runAdb(adbPath, serial, 15*time.Second, "shell", "pm", "path", mobileAppPackage)
	if err != nil {
		if strings.TrimSpace(output) == "" {
			return false, nil
		}
		return false, err
	}
	return strings.Contains(output, "package:"), nil
}

func pushMobileDatabase(adbPath string, serial string, dbPath string) error {
	if _, err := runAdb(adbPath, serial, 30*time.Second, "shell", "am", "force-stop", mobileAppPackage); err != nil {
		return err
	}

	if _, err := runAdb(adbPath, serial, 2*time.Minute, "push", dbPath, "/data/local/tmp/swiki.db"); err != nil {
		return err
	}

	appFilesDir := "/data/data/" + mobileAppPackage + "/files"
	if _, err := runAdb(adbPath, serial, 30*time.Second, "shell", "run-as", mobileAppPackage, "mkdir", "-p", appFilesDir); err != nil {
		return err
	}

	if _, err := runAdb(adbPath, serial, 30*time.Second, "shell", "run-as", mobileAppPackage, "cp", "/data/local/tmp/swiki.db", appFilesDir+"/swiki.db"); err != nil {
		return err
	}

	_, _ = runAdb(adbPath, serial, 15*time.Second, "shell", "rm", "-f", "/data/local/tmp/swiki.db")

	startOut, err := runAdb(adbPath, serial, 30*time.Second, "shell", "am", "start", "-n", mobileAppPackage+"/.MainActivity")
	if err != nil {
		return err
	}
	if strings.Contains(startOut, "Error:") || strings.Contains(startOut, "Exception") {
		return fmt.Errorf("app starten mislukt: %s", strings.TrimSpace(startOut))
	}
	return nil
}

func findLatestMobileExport() (string, string, error) {
	entries, err := os.ReadDir(".")
	if err != nil {
		return "", "", err
	}

	var directories []string
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "export-mobile") {
			continue
		}
		dbPath := filepath.Join(entry.Name(), "swiki.db")
		if info, err := os.Stat(dbPath); err == nil && !info.IsDir() {
			directories = append(directories, entry.Name())
		}
	}

	if len(directories) == 0 {
		return "", "", errors.New("geen mobiele export gevonden; klik eerst op Export to mobile")
	}

	sort.Sort(sort.Reverse(sort.StringSlice(directories)))
	directory := directories[0]
	return directory, filepath.Join(directory, "swiki.db"), nil
}

func findAdb() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("SWIKI_ADB")); configured != "" {
		if _, err := os.Stat(configured); err == nil {
			return configured, nil
		}
	}

	if found, err := exec.LookPath("adb"); err == nil {
		return found, nil
	}

	exe := "adb"
	if runtime.GOOS == "windows" {
		exe = "adb.exe"
	}

	var candidates []string
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if sdk := strings.TrimSpace(os.Getenv(key)); sdk != "" {
			candidates = append(candidates, filepath.Join(sdk, "platform-tools", exe))
		}
	}
	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			candidates = append(candidates, filepath.Join(localAppData, "Android", "Sdk", "platform-tools", exe))
		}
		candidates = append(candidates, `C:\Android\platform-tools\adb.exe`)
	} else if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		candidates = append(candidates, filepath.Join(home, "Library", "Android", "sdk", "platform-tools", exe))
	} else {
		home, _ := os.UserHomeDir()
		candidates = append(candidates, filepath.Join(home, "Android", "Sdk", "platform-tools", exe), "/opt/android-sdk/platform-tools/adb")
	}

	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}

	return "", errors.New("adb niet gevonden; installeer Android platform-tools of stel SWIKI_ADB in")
}

func findAndroidDevice(adbPath string) (string, error) {
	output, err := runCommand(30*time.Second, adbPath, "devices")
	if err != nil {
		return "", err
	}

	configured := strings.TrimSpace(os.Getenv("SWIKI_ANDROID_SERIAL"))
	var serials []string
	hasUnauthorized := false

	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[1] {
		case "device":
			serials = append(serials, fields[0])
		case "unauthorized":
			hasUnauthorized = true
		}
	}

	if configured != "" {
		for _, serial := range serials {
			if serial == configured {
				return serial, nil
			}
		}
		return "", fmt.Errorf("Android-toestel %s is niet verbonden of niet geautoriseerd", configured)
	}

	if len(serials) == 0 {
		if hasUnauthorized {
			return "", errors.New("Android-toestel is niet geautoriseerd; keur USB-debugging toe op het toestel")
		}
		return "", errors.New("geen Android-toestel gevonden; sluit een toestel aan met USB-debugging")
	}

	if len(serials) > 1 {
		sort.Strings(serials)
		return "", fmt.Errorf("meerdere Android-toestellen gevonden (%s); stel SWIKI_ANDROID_SERIAL in", strings.Join(serials, ", "))
	}

	return serials[0], nil
}

func findAndroidProjectDir() (string, error) {
	candidates := []string{"android"}
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), "android"))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("Android-project niet gevonden (map android/)")
}

func ensureAndroidApk(androidDir string) (string, error) {
	apkPath := filepath.Join(androidDir, "app", "build", "outputs", "apk", "debug", "app-debug.apk")
	if apkIsUpToDate(apkPath, androidDir) {
		persistencelocal.SetProgress(55, "Bestaande APK gebruiken...")
		return apkPath, nil
	}

	sdk := findAndroidSDK()
	if sdk == "" {
		return "", errors.New("Android SDK niet gevonden; stel ANDROID_HOME in")
	}
	if findJavaHome(sdk) == "" {
		return "", errors.New("geen geschikte JDK (17-24) gevonden; installeer JDK 21 of stel SWIKI_JAVA_HOME in")
	}

	gradlew := filepath.Join(androidDir, "gradlew")
	var command *exec.Cmd
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	if runtime.GOOS == "windows" {
		gradlewBat := filepath.Join(androidDir, "gradlew.bat")
		if _, err := os.Stat(gradlewBat); err != nil {
			return "", errors.New("gradlew.bat niet gevonden in android/")
		}
		command = exec.CommandContext(ctx, "cmd.exe", "/c", "gradlew.bat", "assembleDebug", "--console=plain")
	} else {
		if _, err := os.Stat(gradlew); err != nil {
			return "", errors.New("gradlew niet gevonden in android/")
		}
		command = exec.CommandContext(ctx, gradlew, "assembleDebug", "--console=plain")
	}
	command.Dir = androidDir
	command.Env = androidEnvironment(sdk)

	persistencelocal.SetProgress(15, "Android-app bouwen (Gradle)...")

	output, err := command.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("APK bouwen duurde te lang")
	}
	if err != nil {
		return "", fmt.Errorf("APK bouwen mislukt: %v\n%s", err, tailString(text, 6000))
	}

	if info, err := os.Stat(apkPath); err != nil || info.IsDir() {
		return "", errors.New("APK is niet gevonden na het bouwen")
	}

	persistencelocal.SetProgress(55, "APK gebouwd")
	return apkPath, nil
}

func apkIsUpToDate(apkPath, androidDir string) bool {
	apkInfo, err := os.Stat(apkPath)
	if err != nil || apkInfo.IsDir() {
		return false
	}
	apkTime := apkInfo.ModTime()

	rootFiles := []string{
		"settings.gradle",
		"build.gradle",
		"gradle.properties",
		filepath.Join("app", "build.gradle"),
		filepath.Join("gradle", "wrapper", "gradle-wrapper.properties"),
	}
	for _, name := range rootFiles {
		info, err := os.Stat(filepath.Join(androidDir, name))
		if err != nil {
			continue
		}
		if info.ModTime().After(apkTime) {
			return false
		}
	}

	newer := false
	_ = filepath.Walk(filepath.Join(androidDir, "app", "src"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if !info.IsDir() && info.ModTime().After(apkTime) {
			newer = true
			return filepath.SkipDir
		}
		return nil
	})

	return !newer
}

func findAndroidSDK() string {
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if sdk := strings.TrimSpace(os.Getenv(key)); sdk != "" {
			if info, err := os.Stat(sdk); err == nil && info.IsDir() {
				return sdk
			}
		}
	}

	var candidates []string
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			candidates = append(candidates, filepath.Join(localAppData, "Android", "Sdk"))
		}
		candidates = append(candidates, `C:\Android`)
	case "darwin":
		candidates = append(candidates, filepath.Join(home, "Library", "Android", "sdk"))
	default:
		candidates = append(candidates, filepath.Join(home, "Android", "Sdk"), "/opt/android-sdk")
	}

	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

func findJavaHome(sdk string) string {
	var candidates []string
	add := func(path string) {
		if strings.TrimSpace(path) != "" {
			candidates = append(candidates, path)
		}
	}

	add(os.Getenv("SWIKI_JAVA_HOME"))

	home, _ := os.UserHomeDir()
	for _, dir := range []string{filepath.Join(home, ".jdks"), filepath.Join(home, ".gradle", "jdks")} {
		if entries, err := os.ReadDir(dir); err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					add(filepath.Join(dir, entry.Name()))
				}
			}
		}
	}

	if runtime.GOOS == "windows" {
		for _, root := range []string{
			filepath.Join(os.Getenv("ProgramFiles"), "Java"),
			filepath.Join(os.Getenv("ProgramFiles"), "Eclipse Adoptium"),
			filepath.Join(os.Getenv("ProgramFiles"), "Microsoft"),
		} {
			if entries, err := os.ReadDir(root); err == nil {
				for _, entry := range entries {
					if entry.IsDir() {
						add(filepath.Join(root, entry.Name()))
					}
				}
			}
		}
		if programFiles := os.Getenv("ProgramFiles"); programFiles != "" {
			add(filepath.Join(programFiles, "Android", "Android Studio", "jbr"))
		}
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			add(filepath.Join(localAppData, "Programs", "Android Studio", "jbr"))
		}
		add(`C:\Program Files\Android\Android Studio\jbr`)
		if sdk != "" {
			add(filepath.Join(sdk, "jbr"))
		}
	} else if runtime.GOOS == "darwin" {
		add("/Applications/Android Studio.app/Contents/jbr/Contents/Home")
	} else {
		add("/opt/android-studio/jbr")
		add(filepath.Join(home, "android-studio", "jbr"))
	}

	add(os.Getenv("JAVA_HOME"))

	javaBinary := "java"
	if runtime.GOOS == "windows" {
		javaBinary = "java.exe"
	}

	for _, candidate := range candidates {
		if info, err := os.Stat(filepath.Join(candidate, "bin", javaBinary)); err != nil || info.IsDir() {
			continue
		}
		major := javaMajorVersion(candidate)
		if major >= 17 && major <= 24 {
			return candidate
		}
	}
	return ""
}

func javaMajorVersion(javaHome string) int {
	release, err := os.ReadFile(filepath.Join(javaHome, "release"))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(release), "\n") {
		if !strings.HasPrefix(line, "JAVA_VERSION=") {
			continue
		}
		version := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "JAVA_VERSION=")), "\"")
		parts := strings.Split(version, ".")
		if len(parts) == 0 {
			return 0
		}
		if parts[0] == "1" && len(parts) > 1 {
			parts = parts[1:]
		}
		major, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0
		}
		return major
	}
	return 0
}

func androidEnvironment(sdk string) []string {
	env := os.Environ()
	if sdk != "" {
		env = setEnvValue(env, "ANDROID_HOME", sdk)
		env = setEnvValue(env, "ANDROID_SDK_ROOT", sdk)
	}
	if javaHome := findJavaHome(sdk); javaHome != "" {
		env = setEnvValue(env, "JAVA_HOME", javaHome)
	}
	return env
}

func setEnvValue(env []string, key, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(env)+1)
	for _, entry := range env {
		name := entry
		if index := strings.Index(entry, "="); index >= 0 {
			name = entry[:index]
		}
		equal := strings.EqualFold(name, key)
		if runtime.GOOS != "windows" {
			equal = name == key
		}
		if !equal {
			result = append(result, entry)
			continue
		}
	}
	result = append(result, prefix+value)
	return result
}

func runAdb(adbPath, serial string, timeout time.Duration, args ...string) (string, error) {
	fullArgs := append([]string{"-s", serial}, args...)
	return runCommand(timeout, adbPath, fullArgs...)
}

func runCommand(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	command := exec.CommandContext(ctx, name, args...)
	output, err := command.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if ctx.Err() == context.DeadlineExceeded {
		return text, fmt.Errorf("%s %s: time-out", filepath.Base(name), strings.Join(args, " "))
	}
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%s %s: %v: %s", filepath.Base(name), strings.Join(args, " "), err, text)
		}
		return text, fmt.Errorf("%s %s: %v", filepath.Base(name), strings.Join(args, " "), err)
	}
	return text, nil
}

func tailString(text string, max int) string {
	if len(text) <= max {
		return text
	}
	return "..." + text[len(text)-max:]
}
