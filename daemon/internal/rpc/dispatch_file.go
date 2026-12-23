package rpc

import (
	"encoding/base64"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/file"
)

func handleListFiles(ev *services.ControlEvent_ListFiles, respond respondFn) {
	files, err := file.Default.ListDirectory(ev.ListFiles.GetServerId(), ev.ListFiles.GetPath())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", files)
	}
}

func handleReadFile(ev *services.ControlEvent_ReadFile, respond respondFn) {
	content, err := file.Default.ReadFile(ev.ReadFile.GetServerId(), ev.ReadFile.GetPath())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", content)
	}
}

func handleWriteFile(ev *services.ControlEvent_WriteFile, respond respondFn) {
	enc := "utf-8"
	if ev.WriteFile.GetEncoding() == "base64" {
		enc = "base64"
	}
	err := file.Default.WriteFile(ev.WriteFile.GetServerId(), ev.WriteFile.GetPath(), ev.WriteFile.GetContent(), enc)
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}

func handleDeleteFile(ev *services.ControlEvent_DeleteFile, respond respondFn) {
	err := file.Default.DeleteFile(ev.DeleteFile.GetServerId(), ev.DeleteFile.GetPath())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}

func handleCreateDirectory(ev *services.ControlEvent_CreateDirectory, respond respondFn) {
	err := file.Default.CreateDirectory(ev.CreateDirectory.GetServerId(), ev.CreateDirectory.GetPath())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}

func handleMoveFile(ev *services.ControlEvent_MoveFile, respond respondFn) {
	err := file.Default.MoveFile(ev.MoveFile.GetServerId(), ev.MoveFile.GetSource(), ev.MoveFile.GetDestination())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}

func handleCopyFile(ev *services.ControlEvent_CopyFile, respond respondFn) {
	err := file.Default.CopyFile(ev.CopyFile.GetServerId(), ev.CopyFile.GetSource(), ev.CopyFile.GetDestination())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}

func handleWriteFileChunk(ev *services.ControlEvent_WriteFileChunk, respond respondFn) {
	req := ev.WriteFileChunk
	enc := req.GetEncoding()
	var data []byte
	var err error
	if enc == "base64" || enc == "" {
		data, err = base64.StdEncoding.DecodeString(req.GetContent())
		if err != nil {
			respond(false, err.Error(), nil)
			return
		}
	} else {
		data = []byte(req.GetContent())
	}
	err = file.Default.WriteChunk(req.GetServerId(), req.GetPath(), req.GetOffset(), data, req.GetFinal())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}

func handleReadFileChunk(ev *services.ControlEvent_ReadFileChunk, respond respondFn) {
	req := ev.ReadFileChunk
	chunk, err := file.Default.ReadChunk(req.GetServerId(), req.GetPath(), req.GetOffset(), req.GetLength())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", chunk)
	}
}

func handleCompressFiles(ev *services.ControlEvent_CompressFiles, respond respondFn) {
	req := ev.CompressFiles
	filename, data, err := file.Default.Compress(req.GetServerId(), req.GetPaths())
	if err != nil {
		respond(false, err.Error(), nil)
		return
	}
	respond(true, "", file.CompressResult{
		Content:  base64.StdEncoding.EncodeToString(data),
		Encoding: "base64",
		Filename: filename,
	})
}

func handleExtractZip(ev *services.ControlEvent_ExtractZip, respond respondFn) {
	req := ev.ExtractZip
	clearExisting := req.GetClearExisting()
	var err error
	if src := req.GetSourcePath(); src != "" {
		err = file.Default.ExtractZipFile(req.GetServerId(), req.GetTargetPath(), src, clearExisting)
	} else {
		enc := req.GetEncoding()
		var data []byte
		if enc == "base64" || enc == "" {
			data, err = base64.StdEncoding.DecodeString(req.GetContent())
			if err != nil {
				respond(false, err.Error(), nil)
				return
			}
		} else {
			data = []byte(req.GetContent())
		}
		err = file.Default.ExtractZip(req.GetServerId(), req.GetTargetPath(), data, clearExisting)
	}
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}
