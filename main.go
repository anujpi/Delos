package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"syscall"
)

type TokenResponse struct {
	Token string `json:"token"`
}
type Platform struct {
	Architecture string `json:"architecture"`
}
type Mainfest struct {
	Digest   string   `json:"digest"`
	Platform Platform `json:"platform"`
}
type ImageList struct {
	Mainfests []Mainfest `json:"manifests"`
}
type Layer struct {
	Digest string `json:"digest"`
}
type ImageFiles struct {
	Layers []Layer `json:"layers"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: delos <command>")
		return
	} else if os.Args[1] == "version" {
		fmt.Println("delos 0.1.0")
		return
	} else if os.Args[1] == "run" {
		run()
	} else if os.Args[1] == "child" {
		child()
	} else if os.Args[1] == "pull" {
		pull()
	} else {
		fmt.Println("Unknown command:", os.Args[1])
		return
	}
}

func run() {
	if len(os.Args) < 4 {
		fmt.Println("Usage: delos run <image> <program>")
		return
	}
	fmt.Println("Running:", os.Args[3])
	// make the cgroup folder
	group := "/sys/fs/cgroup/delos"
	err := os.MkdirAll(group, 0755)
	if err != nil {
		fmt.Println("Could not make group:", err)
		return
	}
	// remove the group once it stops running
	defer os.Remove(group)
	err = os.WriteFile(group+"/memory.max", []byte("100M"), 0644)
	if err != nil {
		fmt.Println("Could not set memory limit:", err)
		return
	}
	err = os.WriteFile(group+"/memory.swap.max", []byte("0"), 0644)
	if err != nil {
		fmt.Println("Could not set swap limit:", err)
		return
	}
	err = os.WriteFile(group+"/pids.max", []byte("20"), 0644)
	if err != nil {
		fmt.Println("Could not limit the number of processes:", err)
		return
	}
	err = os.WriteFile(group+"/cpu.max", []byte("50000 100000"), 0644)
	if err != nil {
		fmt.Println("Could not limit the processor", err)
		return
	}
	groupDir, err := os.Open(group)
	if err != nil {
		fmt.Println("Could not open group:", err)
		return
	}
	defer groupDir.Close()
	args := append([]string{"child"}, os.Args[2:]...)
	cmd := exec.Command("/proc/self/exe", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS,
		UseCgroupFD: true,               // start the container inside the group
		CgroupFD:    int(groupDir.Fd()), // start the process in this group
	}
	err = cmd.Run()
	if err != nil {
		fmt.Println("Problem:", err)
		return
	}
}

func child() {
	err := syscall.Sethostname([]byte(("delos")))
	if err != nil {
		fmt.Println("Could not set hostname:", err)
		return
	}
	image := os.Args[2]
	lower := "/var/lib/delos/" + image
	err = syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, "")
	if err != nil {
		fmt.Println("Could not make mounts private:", err)
		return
	}
	folder, err := os.MkdirTemp("/var/lib/delos", "container-")
	if err != nil {
		fmt.Println("Could not make the container folder:", err)
		return
	}
	fmt.Println("Container folder:", folder)
	parts := []string{"upper", "work", "merged"}
	for _, name := range parts {
		err = os.MkdirAll(folder+"/"+name, 0755)
		if err != nil {
			fmt.Println("Couldnt not make the files:", err)
			return
		}
	}
	root := folder + "/merged"
	options := "lowerdir=" + lower + ",upperdir=" + folder + "/upper,workdir=" + folder + "/work"
	old := root + "/oldroot"
	err = syscall.Mount("overlay", root, "overlay", 0, options)
	if err != nil {
		fmt.Println("Could not mount Alpine:", err)
		return
	}
	err = os.MkdirAll(old, 0700)
	if err != nil {
		fmt.Println("Could not make oldroot:", err)
		return
	}
	err = syscall.PivotRoot(root, old)
	if err != nil {
		fmt.Println("Could not pivot root:", err)
		return
	}
	err = os.Chdir("/")
	if err != nil {
		fmt.Println("Could not go to /:", err)
		return
	}
	err = os.MkdirAll("/proc", 0755)
	if err != nil {
		fmt.Println("Could not make folder /proc:", err)
		return
	}
	err = syscall.Mount("proc", "/proc", "proc", 0, "")
	if err != nil {
		fmt.Println("Could not mount /proc:", err)
		return
	}
	err = syscall.Mount("tmpfs", "/dev", "tmpfs", 0, "mode=755")
	if err != nil {
		fmt.Println("Could not mount /dev:", err)
		return
	}
	// giving the container devices for  program exe
	devices := []string{"null", "zero", "random", "urandom", "tty"}
	for _, name := range devices {
		err = os.WriteFile("/dev/"+name, nil, 0666)
		if err != nil {
			fmt.Println("Could not create device files:", err)
			return
		}
		err = syscall.Mount("/oldroot/dev/"+name, "/dev/"+name, "", syscall.MS_BIND, "")
		if err != nil {
			fmt.Println("Could not mount device:", err)
			return
		}
	}
	err = syscall.Unmount("/oldroot", syscall.MNT_DETACH)
	if err != nil {
		fmt.Println("Could not unmount oldroot:", err)
		return
	}
	err = os.Remove("/oldroot")
	if err != nil {
		fmt.Println("Could not remove oldroot:", err)
		return
	}
	path, err := exec.LookPath(os.Args[3])
	if err != nil {
		fmt.Println("Could not find program:", err)
		return
	}
	err = syscall.Exec(path, os.Args[3:], os.Environ())
	fmt.Println("Could not start program:", err)
}

func pull() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: delos pull <image>")
		return
	}
	image := os.Args[2]
	resp, err := http.Get("https://auth.docker.io/token?service=registry.docker.io&scope=repository:library/" + image + ":pull")
	if err != nil {
		fmt.Println("Not able to find the addres:", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fmt.Println("Docker hub answered with status:", resp.StatusCode)
		return
	}
	var t TokenResponse
	err = json.NewDecoder(resp.Body).Decode(&t)
	if err != nil {
		fmt.Println("Error in the json:", err)
		return
	}
	listResp, err := get("https://registry-1.docker.io/v2/library/"+image+"/manifests/latest", t.Token, "application/vnd.oci.image.index.v1+json")
	if err != nil {
		fmt.Println("Could not get the image list:", err)
		return
	}
	defer listResp.Body.Close()
	var list ImageList
	err = json.NewDecoder(listResp.Body).Decode(&list)
	if err != nil {
		fmt.Println("Error in the json:", err)
		return
	}
	digest := ""
	for _, m := range list.Mainfests {
		if m.Platform.Architecture == "amd64" {
			digest = m.Digest
		}
	}
	if digest == "" {
		fmt.Println("No image found for amd64")
		return
	}
	filesResp, err := get("https://registry-1.docker.io/v2/library/"+image+"/manifests/"+digest, t.Token, "application/vnd.oci.image.manifest.v1+json")
	if err != nil {
		fmt.Println("Files not found:", err)
		return
	}
	defer filesResp.Body.Close()
	var files ImageFiles
	err = json.NewDecoder(filesResp.Body).Decode(&files)
	if err != nil {
		fmt.Println("Files not included:", err)
		return
	}
	folder := "/var/lib/delos/" + image
	err = os.MkdirAll(folder, 0755)
	if err != nil {
		fmt.Println("Dir var/lib/delos not made:", err)
		return
	}

	for _, l := range files.Layers {
		fmt.Println(l.Digest)
		layerResp, err := get("https://registry-1.docker.io/v2/library/"+image+"/blobs/"+l.Digest, t.Token, "*/*")
		if err != nil {
			fmt.Println("Could not download the layer:", err)
			return
		}
		defer layerResp.Body.Close()
		file, err := os.Create("/var/lib/delos/layer.tar.gz")
		if err != nil {
			fmt.Println("File not creaded:", err)
			return
		}
		defer file.Close()
		size, err := io.Copy(file, layerResp.Body)
		if err != nil {
			fmt.Println("File couldnt be copied:", err)
			return
		}
		fmt.Println(size)
		cmd := exec.Command("tar", "-xzf", "/var/lib/delos/layer.tar.gz", "-C", folder)
		cmd.Stderr = os.Stderr
		err = cmd.Run()
		if err != nil {
			fmt.Println("File not found:", err)
			return
		}
	}
}
func get(address string, token string, accept string) (*http.Response, error) {
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		fmt.Println("None found:", err)
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", accept)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("Invalid request:", err)
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("status %d from Docker Hub", resp.StatusCode)
	}
	return resp, nil

}
