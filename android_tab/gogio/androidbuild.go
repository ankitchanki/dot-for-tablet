// SPDX-License-Identifier: Unlicense OR MIT

package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"text/template"

	"golang.org/x/sync/errgroup"
	"golang.org/x/tools/go/packages"
)

type androidTools struct {
	buildtools string
	androidjar string
}

// zip.Writer with a sticky error.
type zipWriter struct {
	err error
	w   *zip.Writer
}

// Writer that saves any errors.
type errWriter struct {
	w   io.Writer
	err *error
}

var exeSuffix string

type manifestData struct {
	AppID              string
	Version            Semver
	MinSDK             int
	TargetSDK          int
	Permissions        []string
	Features           []string
	IconSnip           string
	AppName            string
	Schemes            []string
	PackageQueries     []string
	TabletPrivateVault bool
}

const (
	themes = `<?xml version="1.0" encoding="utf-8"?>
<resources>
	<style name="Theme.GioApp" parent="android:style/Theme.NoTitleBar">
		<item name="android:windowBackground">@android:color/white</item>
	</style>
</resources>`
	themesV21 = `<?xml version="1.0" encoding="utf-8"?>
<resources>
	<style name="Theme.GioApp" parent="android:style/Theme.NoTitleBar">
		<item name="android:windowBackground">@android:color/white</item>

		<item name="android:windowDrawsSystemBarBackgrounds">true</item>
		<item name="android:navigationBarColor">#40000000</item>
		<item name="android:statusBarColor">@android:color/transparent</item>
	</style>
</resources>`
)

func init() {
	if runtime.GOOS == "windows" {
		exeSuffix = ".exe"
	}
}

func buildAndroid(tmpDir string, bi *buildInfo) error {
	sdk := os.Getenv("ANDROID_HOME")
	if sdk == "" {
		return errors.New("please set ANDROID_HOME to the Android SDK path")
	}
	if _, err := os.Stat(sdk); err != nil {
		return err
	}
	platform, err := latestPlatform(sdk)
	if err != nil {
		return err
	}
	buildtools, err := latestTools(sdk)
	if err != nil {
		return err
	}

	tools := &androidTools{
		buildtools: buildtools,
		androidjar: filepath.Join(platform, "android.jar"),
	}
	perms := []string{"default"}
	const permPref = "gioui.org/app/permission/"
	cfg := &packages.Config{
		BuildFlags: []string{"-tags", bi.tags},
		Mode: packages.NeedName +
			packages.NeedFiles +
			packages.NeedImports +
			packages.NeedDeps,
		Env: append(
			os.Environ(),
			"GOOS=android",
			"GOARCH="+bi.archs[0],
			"CGO_ENABLED=1",
		),
	}
	pkgs, err := packages.Load(cfg, bi.pkgPath)
	if err != nil {
		return err
	}
	var extraJars []string
	visitedPkgs := make(map[string]bool)
	var visitPkg func(*packages.Package) error
	visitPkg = func(p *packages.Package) error {
		if len(p.GoFiles) == 0 {
			return nil
		}
		dir := filepath.Dir(p.GoFiles[0])
		jars, err := filepath.Glob(filepath.Join(dir, "*.jar"))
		if err != nil {
			return err
		}
		extraJars = append(extraJars, jars...)
		switch {
		case p.PkgPath == "net":
			perms = append(perms, "network")
		case strings.HasPrefix(p.PkgPath, permPref):
			perms = append(perms, p.PkgPath[len(permPref):])
		}

		for _, imp := range p.Imports {
			if !visitedPkgs[imp.ID] {
				visitPkg(imp)
				visitedPkgs[imp.ID] = true
			}
		}
		return nil
	}
	if err := visitPkg(pkgs[0]); err != nil {
		return err
	}

	var extraJava []string
	if os.Getenv("DOT_TABLET_TEXT_EXPORT") == "1" {
		// Use a temporary copy of the pinned explorer source rather than
		// editing the module cache or packaging a second copy of its class.
		for i, jar := range extraJars {
			if filepath.Base(jar) != "explorer_android.jar" {
				continue
			}
			src, err := os.ReadFile(filepath.Join(filepath.Dir(jar), "explorer_android.java"))
			if err != nil {
				return err
			}
			const original = "intent.setType(MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext.toLowerCase()));"
			const explicit = `if ("md".equalsIgnoreCase(ext)) intent.setType("text/markdown");
                else if ("html".equalsIgnoreCase(ext)) intent.setType("text/html");
                else ` + original
			if bytes.Count(src, []byte(original)) != 1 {
				return errors.New("explorer's document export changed: review tablet MIME types")
			}
			dest := filepath.Join(tmpDir, "explorer_android.java")
			if err := os.WriteFile(dest, bytes.Replace(src, []byte(original), []byte(explicit), 1), 0600); err != nil {
				return err
			}
			extraJars = append(extraJars[:i], extraJars[i+1:]...)
			extraJava = append(extraJava, dest)
			break
		}
		if len(extraJava) == 0 {
			return errors.New("tablet build missing explorer_android.jar")
		}
	}
	if err := compileAndroid(tmpDir, tools, bi, extraJava); err != nil {
		return err
	}
	switch *buildMode {
	case "archive":
		return archiveAndroid(tmpDir, bi, perms)
	case "exe":
		file := *destPath
		if file == "" {
			file = fmt.Sprintf("%s.apk", bi.name)
		}

		isBundle := false
		switch filepath.Ext(file) {
		case ".apk":
		case ".aab":
			isBundle = true
		default:
			return fmt.Errorf("the specified output %q does not end in '.apk' or '.aab'", file)
		}

		if err := exeAndroid(tmpDir, tools, bi, extraJars, perms, isBundle); err != nil {
			return err
		}
		if isBundle {
			return signAAB(tmpDir, file, tools, bi)
		}
		return signAPK(tmpDir, file, tools, bi)
	default:
		panic("unreachable")
	}
}

func compileAndroid(tmpDir string, tools *androidTools, bi *buildInfo, extraJava []string) (err error) {
	androidHome := os.Getenv("ANDROID_HOME")
	if androidHome == "" {
		return errors.New("ANDROID_HOME is not set. Please point it to the root of the Android SDK")
	}
	javac, err := findJavaC()
	if err != nil {
		return fmt.Errorf("could not find javac: %v", err)
	}
	ndkRoot, err := findNDK(androidHome)
	if err != nil {
		return err
	}
	minSDK := max(bi.minsdk, 17)
	tcRoot := filepath.Join(ndkRoot, "toolchains", "llvm", "prebuilt", archNDK())
	var builds errgroup.Group
	for _, a := range bi.archs {
		arch := allArchs[a]
		clang, err := latestCompiler(tcRoot, a, minSDK)
		if err != nil {
			return fmt.Errorf("%s. Please make sure you have NDK >= r19c installed. Use the command `sdkmanager ndk-bundle` to install it.", err)
		}
		if runtime.GOOS == "windows" {
			// Because of https://github.com/android-ndk/ndk/issues/920,
			// we need NDK r19c, not just r19b. Check for the presence of
			// clang++.cmd which is only available in r19c.
			clangpp := clang + "++.cmd"
			if _, err := os.Stat(clangpp); err != nil {
				return fmt.Errorf("NDK version r19b detected, but >= r19c is required. Use the command `sdkmanager ndk-bundle` to install it")
			}
		}
		archDir := filepath.Join(tmpDir, "jni", arch.jniArch)
		if err := os.MkdirAll(archDir, 0o755); err != nil {
			return fmt.Errorf("failed to create %q: %v", archDir, err)
		}
		libFile := filepath.Join(archDir, "libgio.so")
		cmd := exec.Command(
			"go",
			"build",
			"-ldflags=-w -s -extldflags \"-Wl,-z,max-page-size=65536\" "+bi.ldflags,
			"-buildmode=c-shared",
			"-tags", bi.tags,
			"-o", libFile,
			bi.pkgPath,
		)
		cmd.Env = append(
			os.Environ(),
			"GOOS=android",
			"GOARCH="+a,
			"GOARM=7", // Avoid softfloat.
			"CGO_ENABLED=1",
			"CC="+clang,
			"CXX="+clang+"++",
		)
		builds.Go(func() error {
			_, err := runCmd(cmd)
			return err
		})
	}
	appDir, err := runCmd(exec.Command("go", "list", "-tags", bi.tags, "-f", "{{.Dir}}", "gioui.org/app/"))
	if err != nil {
		return err
	}
	javaFiles, err := filepath.Glob(filepath.Join(appDir, "*.java"))
	if err != nil {
		return err
	}
	if len(javaFiles) == 0 {
		return fmt.Errorf("the gioui.org/app package contains no .java files (gioui.org module too old?)")
	}
	if len(javaFiles) > 0 {
		classes := filepath.Join(tmpDir, "classes")
		if err := os.MkdirAll(classes, 0o755); err != nil {
			return err
		}
		javac := exec.Command(
			javac,
			"-target", "1.8",
			"-source", "1.8",
			"-sourcepath", appDir,
			"-bootclasspath", tools.androidjar,
			"-d", classes,
		)
		if bi.appID == "app.dot.tablet" || bi.appID == "app.dot.tablet.forkpreview" {
			// Keep Gio untouched; fail closed if its lifecycle changes.
			if err := tabletActivity(tmpDir, javaFiles, strings.Contains(","+bi.tags+",", ",tabletdebug,")); err != nil {
				return err
			}
			if err := tabletGioView(tmpDir, javaFiles); err != nil {
				return err
			}
			javac.Args = append(javac.Args, "-classpath", filepath.Join(bi.pkgDir, "installer.jar"))
		}
		javac.Args = append(javac.Args, javaFiles...)
		javac.Args = append(javac.Args, extraJava...)
		builds.Go(func() error {
			_, err := runCmd(javac)
			return err
		})
	}
	return builds.Wait()
}

func archiveAndroid(tmpDir string, bi *buildInfo, perms []string) (err error) {
	aarFile := *destPath
	if aarFile == "" {
		aarFile = fmt.Sprintf("%s.aar", bi.name)
	}
	if filepath.Ext(aarFile) != ".aar" {
		return fmt.Errorf("the specified output %q does not end in '.aar'", aarFile)
	}
	aar, err := os.Create(aarFile)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := aar.Close(); err == nil {
			err = cerr
		}
	}()
	aarw := newZipWriter(aar)
	defer aarw.Close()
	aarw.Create("R.txt")
	themesXML := aarw.Create("res/values/themes.xml")
	themesXML.Write([]byte(themes))
	themesXML21 := aarw.Create("res/values-v21/themes.xml")
	themesXML21.Write([]byte(themesV21))
	permissions, features := getPermissions(perms)
	// Disable input emulation on ChromeOS.
	manifest := aarw.Create("AndroidManifest.xml")
	manifestSrc := manifestData{
		AppID:       bi.appID,
		MinSDK:      bi.minsdk,
		Permissions: permissions,
		Features:    features,
	}
	tmpl, err := template.New("manifest").Parse(
		`<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="{{.AppID}}">
        <uses-sdk android:minSdkVersion="{{.MinSDK}}"/>
{{range .Permissions}}	<uses-permission android:name="{{.}}"/>
{{end}}{{range .Features}}	<uses-feature android:{{.}} android:required="false"/>
{{end}}</manifest>
`)
	if err != nil {
		panic(err)
	}
	err = tmpl.Execute(manifest, manifestSrc)
	proguard := aarw.Create("proguard.txt")
	proguard.Write([]byte(`-keep class org.gioui.** { *; }`))

	for _, a := range bi.archs {
		arch := allArchs[a]
		libFile := filepath.Join("jni", arch.jniArch, "libgio.so")
		aarw.Add(filepath.ToSlash(libFile), filepath.Join(tmpDir, libFile))
	}
	classes := filepath.Join(tmpDir, "classes")
	if _, err := os.Stat(classes); err == nil {
		jarFile := filepath.Join(tmpDir, "classes.jar")
		if err := writeJar(jarFile, classes); err != nil {
			return err
		}
		aarw.Add("classes.jar", jarFile)
	}
	return aarw.Close()
}

func exeAndroid(tmpDir string, tools *androidTools, bi *buildInfo, extraJars, perms []string, isBundle bool) (err error) {
	classes := filepath.Join(tmpDir, "classes")
	var classFiles []string
	err = filepath.Walk(classes, func(path string, f os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if filepath.Ext(path) == ".class" {
			classFiles = append(classFiles, path)
		}
		return nil
	})
	classFiles = append(classFiles, extraJars...)
	dexDir := filepath.Join(tmpDir, "apk")
	if err := os.MkdirAll(dexDir, 0o755); err != nil {
		return err
	}
	minSDK := max(bi.minsdk, 16)
	// https://developer.android.com/distribute/best-practices/develop/target-sdk
	targetSDK := 35
	if bi.targetsdk > 0 {
		targetSDK = bi.targetsdk
	}
	if minSDK > targetSDK {
		targetSDK = minSDK
	}
	if len(classFiles) > 0 {
		d8 := exec.Command(
			filepath.Join(tools.buildtools, "d8"),
			"--lib", tools.androidjar,
			"--output", dexDir,
			"--min-api", strconv.Itoa(minSDK),
		)
		d8.Args = append(d8.Args, classFiles...)
		if _, err := runCmd(d8); err != nil {
			major, minor, ok := determineJDKVersion()
			if ok && (major != 1 || minor != 8) {
				return fmt.Errorf("unsupported JDK version %d.%d, expected 1.8\nd8 error: %v", major, minor, err)
			}
			return err
		}
	}

	// Compile resources.
	resDir := filepath.Join(tmpDir, "res")
	valDir := filepath.Join(resDir, "values")
	v21Dir := filepath.Join(resDir, "values-v21")
	for _, dir := range []string{valDir, v21Dir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	iconSnip := ""
	if _, err := os.Stat(bi.iconPath); err == nil {
		variants := []iconVariant{
			{path: filepath.Join("mipmap-hdpi", "ic_launcher.png"), size: 72},
			{path: filepath.Join("mipmap-xhdpi", "ic_launcher.png"), size: 96},
			{path: filepath.Join("mipmap-xxhdpi", "ic_launcher.png"), size: 144},
			{path: filepath.Join("mipmap-xxxhdpi", "ic_launcher.png"), size: 192},
		}
		// The tablet opts in to native adaptive layers.
		if *adaptiveRes != "" {
			variants = append(variants, iconVariant{path: filepath.Join("mipmap-mdpi", "ic_launcher.png"), size: 48})
			if err := os.CopyFS(resDir, os.DirFS(*adaptiveRes)); err != nil {
				return fmt.Errorf("copy adaptive launcher resources: %w", err)
			}
			iconSnip = `android:icon="@mipmap/ic_launcher" android:roundIcon="@mipmap/ic_launcher"`
		} else {
			variants = append(variants, []iconVariant{
				{path: filepath.Join("mipmap-mdpi", "ic_launcher_adaptive.png"), size: 108},
				{path: filepath.Join("mipmap-hdpi", "ic_launcher_adaptive.png"), size: 162},
				{path: filepath.Join("mipmap-xhdpi", "ic_launcher_adaptive.png"), size: 216},
				{path: filepath.Join("mipmap-xxhdpi", "ic_launcher_adaptive.png"), size: 324},
				{path: filepath.Join("mipmap-xxxhdpi", "ic_launcher_adaptive.png"), size: 432},
			}...)
			v26mipmapDir := filepath.Join(resDir, "mipmap-anydpi-v26")
			if err := os.MkdirAll(v26mipmapDir, 0o755); err != nil {
				return err
			}
			err = os.WriteFile(filepath.Join(v26mipmapDir, `ic_launcher.xml`), []byte(`<?xml version="1.0" encoding="utf-8"?>
<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@mipmap/ic_launcher_adaptive" />
    <foreground android:drawable="@mipmap/ic_launcher_adaptive" />
</adaptive-icon>`), 0o660)
			if err != nil {
				return err
			}
			iconSnip = `android:icon="@mipmap/ic_launcher"`
		}
		if err := buildIcons(resDir, bi.iconPath, variants); err != nil {
			return err
		}
	} else if *adaptiveRes != "" {
		return fmt.Errorf("adaptive launcher requires a legacy icon: %w", err)
	}
	err = os.WriteFile(filepath.Join(valDir, "themes.xml"), []byte(themes), 0o660)
	if err != nil {
		return err
	}
	err = os.WriteFile(filepath.Join(v21Dir, "themes.xml"), []byte(themesV21), 0o660)
	if err != nil {
		return err
	}
	resZip := filepath.Join(tmpDir, "resources.zip")
	aapt2 := filepath.Join(tools.buildtools, "aapt2")
	_, err = runCmd(exec.Command(
		aapt2,
		"compile",
		"-o", resZip,
		"--dir", resDir))
	if err != nil {
		return err
	}

	// Link APK.
	permissions, features := getPermissions(perms)
	appName := bi.name // dot!: the name as given ("dot"), not capitalised
	manifestSrc := manifestData{
		AppID:              bi.appID,
		Version:            bi.version,
		MinSDK:             minSDK,
		TargetSDK:          targetSDK,
		Permissions:        permissions,
		Features:           features,
		IconSnip:           iconSnip,
		AppName:            appName,
		Schemes:            bi.schemes,
		PackageQueries:     bi.packageQueries,
		TabletPrivateVault: (bi.appID == "app.dot.tablet" || bi.appID == "app.dot.tablet.forkpreview") && os.Getenv("DOT_TABLET_PRIVATE_VAULT") == "1",
	}
	tmpl, err := template.New("test").Parse(
		`<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android"
	package="{{.AppID}}"
	android:versionCode="{{.Version.VersionCode}}"
	android:versionName="{{.Version}}">
	{{if .PackageQueries}}
 	<queries>
	    {{range .PackageQueries}}
        <package android:name="{{.}}" />
        {{end}}
    </queries>
	{{end}}
	<uses-sdk android:minSdkVersion="{{.MinSDK}}" android:targetSdkVersion="{{.TargetSDK}}" />
{{range .Permissions}}	<uses-permission android:name="{{.}}"/>
{{end}}{{range .Features}}	<uses-feature android:{{.}} android:required="false"/>
{{end}}{{if .TabletPrivateVault}}
    <uses-permission android:name="android.permission.USE_BIOMETRIC" />
{{end}}	<application {{.IconSnip}} android:label="{{.AppName}}">
    {{if .TabletPrivateVault}}
        <activity android:name="app.dot.TabletPrivateNoteActivity"
            android:exported="false"
            android:excludeFromRecents="true"
            android:taskAffinity="{{.AppID}}.privateNote"
            android:launchMode="singleTask"
            android:documentLaunchMode="never"
            android:label="Private note"
            android:windowSoftInputMode="adjustResize" />
    {{end}}
		{{if eq .AppID "app.dot.tablet" "app.dot.tablet.forkpreview"}}
		<provider android:name="app.dot.TabletShareProvider"
			android:authorities="{{.AppID}}.share"
			android:exported="false"
			android:grantUriPermissions="true" />
		{{end}}
		<activity android:name="org.gioui.GioActivity"
			{{if eq .AppID "app.dot.tablet" "app.dot.tablet.forkpreview"}}android:enableOnBackInvokedCallback="true" android:resizeableActivity="true"{{end}}
			android:label="{{.AppName}}"
			android:theme="@style/Theme.GioApp"
			android:configChanges="screenSize|screenLayout|smallestScreenSize|orientation|keyboardHidden{{if eq .AppID "app.dot.tablet" "app.dot.tablet.forkpreview"}}|density{{end}}"
			android:windowSoftInputMode="adjustResize"
			android:launchMode="singleInstance"
			android:exported="true">
			<intent-filter>
				<action android:name="android.intent.action.MAIN" />
				<category android:name="android.intent.category.LAUNCHER" />
			</intent-filter>
			{{if eq .AppID "app.dot.tablet" "app.dot.tablet.forkpreview"}}
			<intent-filter>
				<action android:name="android.intent.action.VIEW" />
				<category android:name="android.intent.category.DEFAULT" />
				<data android:scheme="content" />
				<data android:mimeType="text/html" />
				<data android:mimeType="application/xhtml+xml" />
				<data android:mimeType="text/markdown" />
				<data android:mimeType="text/x-markdown" />
				<data android:mimeType="text/plain" />
				<data android:mimeType="application/pdf" />
				<data android:mimeType="application/epub+zip" />
				<data android:mimeType="application/vnd.openxmlformats-officedocument.wordprocessingml.document" />
				<data android:mimeType="image/png" />
				<data android:mimeType="image/jpeg" />
				<data android:mimeType="image/webp" />
				<data android:mimeType="image/gif" />
			</intent-filter>
			{{end}}
			{{range .Schemes}}
			<intent-filter>
				<action android:name="android.intent.action.VIEW"></action>
				<category android:name="android.intent.category.DEFAULT"></category>
				<category android:name="android.intent.category.BROWSABLE"></category>
				<data android:scheme="{{.}}"></data>
			</intent-filter>
			{{end}}
		</activity>
	</application>
</manifest>`)
	var manifestBuffer bytes.Buffer
	if err := tmpl.Execute(&manifestBuffer, manifestSrc); err != nil {
		return err
	}
	manifest := filepath.Join(tmpDir, "AndroidManifest.xml")
	if err := os.WriteFile(manifest, manifestBuffer.Bytes(), 0o660); err != nil {
		return err
	}

	linkAPK := filepath.Join(tmpDir, "link.apk")

	args := []string{
		"link",
		"--manifest", manifest,
		"-I", tools.androidjar,
		"-o", linkAPK,
	}
	if isBundle {
		args = append(args, "--proto-format")
	}
	args = append(args, resZip)

	if _, err := runCmd(exec.Command(aapt2, args...)); err != nil {
		return err
	}

	// The Go standard library archive/zip doesn't support appending to zip
	// files. Copy files from `link.apk` (generated by aapt2) along with classes.dex and
	// the Go libraries to a new `app.zip` file.

	// Load link.apk as zip.
	linkAPKZip, err := zip.OpenReader(linkAPK)
	if err != nil {
		return err
	}
	defer linkAPKZip.Close()

	// Create new "APK".
	unsignedAPK := filepath.Join(tmpDir, "app.zip")
	unsignedAPKFile, err := os.Create(unsignedAPK)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := unsignedAPKFile.Close(); err == nil {
			err = cerr
		}
	}()
	unsignedAPKZip := zip.NewWriter(unsignedAPKFile)
	defer unsignedAPKZip.Close()

	// Copy files from linkAPK to unsignedAPK.
	for _, f := range linkAPKZip.File {
		header := zip.FileHeader{
			Name:   f.FileHeader.Name,
			Method: f.FileHeader.Method,
		}

		if isBundle {
			// AAB have pre-defined folders.
			switch header.Name {
			case "AndroidManifest.xml":
				header.Name = "manifest/AndroidManifest.xml"
			}
		}

		w, err := unsignedAPKZip.CreateHeader(&header)
		if err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		if _, err := io.Copy(w, r); err != nil {
			return err
		}
	}

	// Append new files (that doesn't exists inside the link.apk).
	appendToZip := func(path string, file string) error {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		w, err := unsignedAPKZip.CreateHeader(&zip.FileHeader{
			Name:   filepath.ToSlash(path),
			Method: zip.Deflate,
		})
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return err
	}

	// Append Go binaries (libgio.so).
	for _, a := range bi.archs {
		arch := allArchs[a]
		libFile := filepath.Join(arch.jniArch, "libgio.so")
		if err := appendToZip(filepath.Join("lib", libFile), filepath.Join(tmpDir, "jni", libFile)); err != nil {
			return err
		}
	}

	if root := os.Getenv("DOT_TABLET_OCR_DIR"); root != "" {
		for _, abi := range bi.archs {
			arch := allArchs[abi].jniArch
			for _, name := range []string{"libjpeg.so", "libleptonica.so", "libpngx.so", "libtesseract.so"} {
				if err := appendToZip(filepath.Join("lib", arch, name), filepath.Join(root, "jni", arch, name)); err != nil {
					return fmt.Errorf("OCR native dependency: %w", err)
				}
			}
		}
		for _, name := range []string{"eng.traineddata", "hin.traineddata"} {
			if err := appendToZip(filepath.Join("assets", "ocr", name), filepath.Join(root, name)); err != nil {
				return fmt.Errorf("OCR model: %w", err)
			}
		}
		notices := os.Getenv("DOT_TABLET_OCR_NOTICES")
		if notices == "" {
			return errors.New("OCR packaging requires DOT_TABLET_OCR_NOTICES")
		}
		if err := appendToZip("assets/ocr/NOTICE.txt", filepath.Join(notices, "ocr-notices.txt")); err != nil {
			return fmt.Errorf("OCR notices: %w", err)
		}
		for _, name := range []string{"Tesseract4Android.txt", "Tesseract.txt", "TessdataFast.txt", "Leptonica.txt", "Libpng.txt", "Libjpeg-IJG-README.txt"} {
			if err := appendToZip(filepath.Join("assets", "ocr", "licenses", name), filepath.Join(notices, "ocr_licenses", name)); err != nil {
				return fmt.Errorf("OCR license: %w", err)
			}
		}
	}

	// Append classes.dex.
	if len(classFiles) > 0 {
		classesFolder := "classes.dex"
		if isBundle {
			classesFolder = "dex/classes.dex"
		}
		if err := appendToZip(classesFolder, filepath.Join(dexDir, "classes.dex")); err != nil {
			return err
		}
	}

	return unsignedAPKZip.Close()
}

func determineJDKVersion() (int, int, bool) {
	path, err := findJavaC()
	if err != nil {
		return 0, 0, false
	}
	java := exec.Command(filepath.Join(filepath.Dir(path), "java"), "-version")
	out, err := java.CombinedOutput()
	if err != nil {
		return 0, 0, false
	}
	var vendor string
	var major, minor int
	_, err = fmt.Sscanf(string(out), "%s version \"%d.%d", &vendor, &major, &minor)
	return major, minor, err == nil
}

func signAPK(tmpDir string, apkFile string, tools *androidTools, bi *buildInfo) error {
	if err := zipalign(tools, filepath.Join(tmpDir, "app.zip"), apkFile); err != nil {
		return err
	}

	if bi.key == "" {
		if err := defaultAndroidKeystore(tmpDir, bi); err != nil {
			return err
		}
	}

	_, err := runCmd(exec.Command(
		filepath.Join(tools.buildtools, "apksigner"),
		"sign",
		"--ks-pass", "pass:"+bi.password,
		"--ks", bi.key,
		apkFile,
	))

	return err
}

func signAAB(tmpDir string, aabFile string, tools *androidTools, bi *buildInfo) error {
	allBundleTools, err := filepath.Glob(filepath.Join(tools.buildtools, "bundletool*.jar"))
	if err != nil {
		return err
	}

	bundletool := ""
	for _, v := range allBundleTools {
		bundletool = v
		break
	}

	if bundletool == "" {
		return fmt.Errorf("bundletool was not found at %s. Download it from https://github.com/google/bundletool/releases and move to the respective folder", tools.buildtools)
	}

	_, err = runCmd(exec.Command(
		"java",
		"-jar", bundletool,
		"build-bundle",
		"--modules="+filepath.Join(tmpDir, "app.zip"),
		"--output="+filepath.Join(tmpDir, "app.aab"),
	))
	if err != nil {
		return err
	}

	if err := zipalign(tools, filepath.Join(tmpDir, "app.aab"), aabFile); err != nil {
		return err
	}

	if bi.key == "" {
		if err := defaultAndroidKeystore(tmpDir, bi); err != nil {
			return err
		}
	}

	keytoolList, err := runCmd(exec.Command(
		"keytool",
		"-keystore", bi.key,
		"-list",
		"-keypass", bi.password,
		"-v",
	))
	if err != nil {
		return err
	}

	var alias string
	for t := range strings.SplitSeq(keytoolList, "\n") {
		if i, _ := fmt.Sscanf(t, "Alias name: %s", &alias); i > 0 {
			break
		}
	}

	_, err = runCmd(exec.Command(
		filepath.Join("jarsigner"),
		"-sigalg", "SHA256withRSA",
		"-digestalg", "SHA-256",
		"-keystore", bi.key,
		"-storepass", bi.password,
		aabFile,
		strings.TrimSpace(alias),
	))

	return err
}

func zipalign(tools *androidTools, input, output string) error {
	_, err := runCmd(exec.Command(
		filepath.Join(tools.buildtools, "zipalign"),
		"-f",
		"4", // 32-bit alignment.
		input,
		output,
	))
	return err
}

func defaultAndroidKeystore(tmpDir string, bi *buildInfo) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	// Use debug.keystore, if exists.
	bi.key = filepath.Join(home, ".android", "debug.keystore")
	bi.password = "android"
	if _, err := os.Stat(bi.key); err == nil {
		return nil
	}

	// Generate new key.
	bi.key = filepath.Join(tmpDir, "sign.keystore")
	keytool, err := findKeytool()
	if err != nil {
		return err
	}
	_, err = runCmd(exec.Command(
		keytool,
		"-genkey",
		"-keystore", bi.key,
		"-storepass", bi.password,
		"-alias", "android",
		"-keyalg", "RSA", "-keysize", "2048",
		"-validity", "10000",
		"-noprompt",
		"-dname", "CN=android",
	))
	return err
}

func findNDK(androidHome string) (string, error) {
	ndks, err := filepath.Glob(filepath.Join(androidHome, "ndk", "*"))
	if err != nil {
		return "", err
	}
	if bestNDK, found := latestVersionPath(ndks); found {
		return bestNDK, nil
	}
	// The old NDK path was $ANDROID_HOME/ndk-bundle.
	ndkBundle := filepath.Join(androidHome, "ndk-bundle")
	if _, err := os.Stat(ndkBundle); err == nil {
		return ndkBundle, nil
	}
	// Certain non-standard NDK isntallations set the $ANDROID_NDK_ROOT
	// environment variable
	if ndkBundle, ok := os.LookupEnv("ANDROID_NDK_ROOT"); ok {
		if _, err := os.Stat(ndkBundle); err == nil {
			return ndkBundle, nil
		}
	}

	return "", fmt.Errorf("no NDK found in $ANDROID_HOME (%s). Set $ANDROID_NDK_ROOT or use `sdkmanager ndk-bundle` to install the NDK", androidHome)
}

func findKeytool() (string, error) {
	javaHome := os.Getenv("JAVA_HOME")
	if javaHome == "" {
		return exec.LookPath("keytool")
	}

	// bin, instead of "jre". "jre" was for older JVM it seems.
	keytool := filepath.Join(javaHome, "bin", "keytool"+exeSuffix)
	if _, err := os.Stat(keytool); err != nil {
		return "", err
	}
	return keytool, nil
}

func findJavaC() (string, error) {
	javaHome := os.Getenv("JAVA_HOME")
	if javaHome == "" {
		return exec.LookPath("javac")
	}
	javac := filepath.Join(javaHome, "bin", "javac"+exeSuffix)
	if _, err := os.Stat(javac); err != nil {
		return "", err
	}
	return javac, nil
}

func writeJar(jarFile, dir string) (err error) {
	jar, err := os.Create(jarFile)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := jar.Close(); err == nil {
			err = cerr
		}
	}()
	jarw := newZipWriter(jar)
	const manifestHeader = `Manifest-Version: 1.0
Created-By: 1.0 (Go)

`
	jarw.Create("META-INF/MANIFEST.MF").Write([]byte(manifestHeader))
	err = filepath.Walk(dir, func(path string, f os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if f.IsDir() {
			return nil
		}
		if filepath.Ext(path) == ".class" {
			rel := filepath.ToSlash(path[len(dir)+1:])
			jarw.Add(rel, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return jarw.Close()
}

func archNDK() string {
	var arch string
	switch runtime.GOARCH {
	case "386":
		arch = "x86"
	case "amd64":
		arch = "x86_64"
	case "arm64":
		if runtime.GOOS == "darwin" {
			// Workaround for arm64 macOS. This will keep working until
			// Apple deprecates Rosetta 2.
			arch = "x86_64"
		} else {
			panic("unsupported GOARCH: " + runtime.GOARCH)
		}
	default:
		panic("unsupported GOARCH: " + runtime.GOARCH)
	}
	return runtime.GOOS + "-" + arch
}

func getPermissions(ps []string) ([]string, []string) {
	var permissions, features []string
	seenPermissions := make(map[string]bool)
	seenFeatures := make(map[string]bool)
	for _, perm := range ps {
		for _, x := range AndroidPermissions[perm] {
			if !seenPermissions[x] {
				permissions = append(permissions, x)
				seenPermissions[x] = true
			}
		}
		for _, x := range AndroidFeatures[perm] {
			if !seenFeatures[x] {
				features = append(features, x)
				seenFeatures[x] = true
			}
		}
	}
	return permissions, features
}

func latestPlatform(sdk string) (string, error) {
	allPlats, err := filepath.Glob(filepath.Join(sdk, "platforms", "android-*"))
	if err != nil {
		return "", err
	}
	var bestVer int
	var bestPlat string
	for _, platform := range allPlats {
		_, name := filepath.Split(platform)
		// The glob above guarantees the "android-" prefix.
		verStr := name[len("android-"):]
		ver, err := strconv.Atoi(verStr)
		if err != nil {
			continue
		}
		if ver < bestVer {
			continue
		}
		bestVer = ver
		bestPlat = platform
	}
	if bestPlat == "" {
		return "", fmt.Errorf("no platforms found in %q", sdk)
	}
	return bestPlat, nil
}

func latestCompiler(tcRoot, a string, minsdk int) (string, error) {
	arch := allArchs[a]
	allComps, err := filepath.Glob(filepath.Join(tcRoot, "bin", arch.clangArch+"*-clang"))
	if err != nil {
		return "", err
	}
	var bestVer int
	var firstVer int
	var bestCompiler string
	var firstCompiler string
	for _, compiler := range allComps {
		var ver int
		pattern := filepath.Join(tcRoot, "bin", arch.clangArch) + "%d-clang"
		if n, err := fmt.Sscanf(compiler, pattern, &ver); n < 1 || err != nil {
			continue
		}
		if firstCompiler == "" || ver < firstVer {
			firstVer = ver
			firstCompiler = compiler
		}
		if ver < bestVer {
			continue
		}
		if ver > minsdk {
			continue
		}
		bestVer = ver
		bestCompiler = compiler
	}
	if bestCompiler == "" {
		bestCompiler = firstCompiler
	}
	if bestCompiler == "" {
		return "", fmt.Errorf("no NDK compiler found for architecture %s in %s", a, tcRoot)
	}
	return bestCompiler, nil
}

func latestTools(sdk string) (string, error) {
	allTools, err := filepath.Glob(filepath.Join(sdk, "build-tools", "*"))
	if err != nil {
		return "", err
	}
	tools, found := latestVersionPath(allTools)
	if !found {
		return "", fmt.Errorf("no build-tools found in %q", sdk)
	}
	return tools, nil
}

// latestVersionFile finds the path with the highest version
// among paths on the form
//
//	/some/path/major.minor.patch
func latestVersionPath(paths []string) (string, bool) {
	var bestVer [3]int
	var bestDir string
loop:
	for _, path := range paths {
		name := filepath.Base(path)
		s := strings.SplitN(name, ".", 3)
		var version [3]int
		for i, v := range s {
			v, err := strconv.Atoi(v)
			if err != nil {
				continue loop
			}
			if v < bestVer[i] {
				continue loop
			}
			if v > bestVer[i] {
				break
			}
			version[i] = v
		}
		bestVer = version
		bestDir = path
	}
	return bestDir, bestDir != ""
}

func newZipWriter(w io.Writer) *zipWriter {
	return &zipWriter{
		w: zip.NewWriter(w),
	}
}

func (z *zipWriter) Close() error {
	err := z.w.Close()
	if z.err == nil {
		z.err = err
	}
	return z.err
}

func (z *zipWriter) Create(name string) io.Writer {
	if z.err != nil {
		return io.Discard
	}
	w, err := z.w.Create(name)
	if err != nil {
		z.err = err
		return io.Discard
	}
	return &errWriter{w: w, err: &z.err}
}

func (z *zipWriter) Store(name, file string) {
	z.add(name, file, false)
}

func (z *zipWriter) Add(name, file string) {
	z.add(name, file, true)
}

func (z *zipWriter) add(name, file string, compressed bool) {
	if z.err != nil {
		return
	}
	f, err := os.Open(file)
	if err != nil {
		z.err = err
		return
	}
	defer f.Close()
	fh := &zip.FileHeader{
		Name: name,
	}
	if compressed {
		fh.Method = zip.Deflate
	}
	w, err := z.w.CreateHeader(fh)
	if err != nil {
		z.err = err
		return
	}
	if _, err := io.Copy(w, f); err != nil {
		z.err = err
		return
	}
}

func (w *errWriter) Write(p []byte) (n int, err error) {
	if err := *w.err; err != nil {
		return 0, err
	}
	n, err = w.w.Write(p)
	*w.err = err
	return
}

// Gio drops the action, grant flags and MIME before forwarding URL events.
// Intercept the original Intent after its native view is ready, both for
// onCreate and onNewIntent. Don't import again after a configuration restart.
func tabletActivity(tmpDir string, sources []string, diagnostics bool) error {
	for i, src := range sources {
		if filepath.Base(src) != "GioActivity.java" {
			continue
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		const cold, warm = "onNewIntent(this.getIntent());", "view.onIntentEvent(intent);"
		const destroy, pause, resume = "view.destroy();", "view.pause();", "view.resume();"
		for _, hook := range []string{destroy, pause, resume} {
			if bytes.Count(b, []byte(hook)) != 1 {
				return errors.New("review tablet HTML handling: GioActivity lifecycle changed")
			}
		}
		b = bytes.Replace(b, []byte(destroy), []byte("app.dot.TabletPenText.detach(this); app.dot.TabletHTML.detach(this); "+destroy), 1)
		b = bytes.Replace(b, []byte(pause), []byte("app.dot.TabletHTML.pause(this, true); "+pause), 1)
		b = bytes.Replace(b, []byte(resume), []byte(resume+" app.dot.TabletHTML.pause(this, false);"), 1)
		const viewField = "private GioView view;"
		const start, stop = "view.start();", "view.stop();"
		for _, hook := range []string{viewField, start, stop} {
			if bytes.Count(b, []byte(hook)) != 1 {
				return errors.New("review tablet hardware input handling: GioActivity lifecycle changed")
			}
		}
		b = bytes.Replace(b, []byte(viewField), []byte(viewField+
			"\n\tprivate final app.dot.TabletInputDevices tabletInputDevices = new app.dot.TabletInputDevices();"), 1)
		b = bytes.Replace(b, []byte(start), []byte("tabletInputDevices.start(this); "+start), 1)
		b = bytes.Replace(b, []byte(stop), []byte("tabletInputDevices.stop(); "+stop), 1)
		if diagnostics {
			for call, hook := range map[string]string{
				"view.start();": "app.dot.TabletDiagnostics.lifecycle(true); ",
				"view.stop();":  "app.dot.TabletDiagnostics.lifecycle(false); ",
			} {
				if bytes.Count(b, []byte(call)) != 1 {
					return errors.New("review tablet diagnostics: GioActivity visibility changed")
				}
				b = bytes.Replace(b, []byte(call), []byte(hook+call), 1)
			}
		}
		if bytes.Count(b, []byte(cold)) != 1 || bytes.Count(b, []byte(warm)) != 1 {
			return errors.New("review tablet document handling: GioActivity lifecycle changed")
		}
		b = bytes.Replace(b, []byte(cold), []byte("app.dot.TabletHTML.attach(this); app.dot.TabletPenText.attach(this); app.dot.TabletOpen.attachDrop(this, view); if (state == null) "+cold), 1)
		b = bytes.Replace(b, []byte(warm), []byte("if (!app.dot.TabletOpen.handle(this, intent)) "+warm), 1)
		sources[i] = filepath.Join(tmpDir, "GioActivity.java")
		return os.WriteFile(sources[i], b, 0600)
	}
	return errors.New("missing GioActivity for tablet document handling")
}

// Extend only the tablet build behind the status bar. Gio will still
// deliver its system insets to Go and update icon colors from luminance.
func tabletGioView(tmpDir string, sources []string) error {
	for i, src := range sources {
		if filepath.Base(src) != "GioView.java" {
			continue
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		const flags = "View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_LAYOUT_STABLE"
		const color = "window.setStatusBarColor(color);"
		if bytes.Count(b, []byte(flags)) != 1 || bytes.Count(b, []byte(color)) != 1 {
			return errors.New("review tablet edge-to-edge: GioView system bar handling changed")
		}
		b = bytes.Replace(b, []byte(flags), []byte(flags+" | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN"), 1)
		b = bytes.Replace(b, []byte(color), []byte(
			"window.clearFlags(WindowManager.LayoutParams.FLAG_TRANSLUCENT_STATUS); "+
				"window.setStatusBarColor(android.graphics.Color.TRANSPARENT); "+
				"if (Build.VERSION.SDK_INT >= 29) window.setStatusBarContrastEnforced(false);"), 1)
		const genericMotion = "public boolean onGenericMotionEvent(MotionEvent event) {"
		const hoverMotion = "protected boolean dispatchHoverEvent(MotionEvent event) {"
		const touchMotion = "public boolean onTouchEvent(MotionEvent event) {"
		const pauseView = "public void pause() {"
		const destroyView = "public void destroy() {"
		for _, signature := range []string{genericMotion, hoverMotion, touchMotion, pauseView, destroyView} {
			if bytes.Count(b, []byte(signature)) != 1 {
				return errors.New("review tablet barrel button dispatch: GioView event handling changed")
			}
		}
		b = bytes.Replace(b, []byte(genericMotion), []byte(genericMotion+"\n\t\ttabletBarrelButtons.generic(event);"), 1)
		b = bytes.Replace(b, []byte("@Override "+genericMotion), []byte(
			"private final app.dot.TabletBarrelButtons tabletBarrelButtons = new app.dot.TabletBarrelButtons();\n\n\t@Override "+genericMotion), 1)
		// Android routes pointer hover here, separately from generic button events.
		b = bytes.Replace(b, []byte(hoverMotion), []byte(hoverMotion+"\n\t\tif (!accessManager.isTouchExplorationEnabled()) tabletBarrelButtons.generic(event);"), 1)
		b = bytes.Replace(b, []byte(touchMotion), []byte(touchMotion+"\n\t\ttabletBarrelButtons.contact(event);"), 1)
		for _, signature := range []string{pauseView, destroyView} {
			b = bytes.Replace(b, []byte(signature), []byte(signature+"\n\t\ttabletBarrelButtons.cancel();"), 1)
		}
		if os.Getenv("DOT_TABLET_PREDICTION") == "1" {
			const beforeDispatch = "\n\t\tdispatchMotionEvent(event);\n\t\treturn true;\n\t}\n\n\tprivate void setCursor"
			if bytes.Count(b, []byte(beforeDispatch)) != 1 {
				return errors.New("review tablet prediction: GioView touch dispatch changed")
			}
			b = bytes.Replace(b, []byte(beforeDispatch),
				[]byte("\n\t\tapp.dot.TabletMotionPrediction.record(this, event);"+beforeDispatch), 1)
		}
		sources[i] = filepath.Join(tmpDir, "GioView.java")
		return os.WriteFile(sources[i], b, 0600)
	}
	return errors.New("missing GioView for tablet edge-to-edge")
}
