import {
  useState,
  useRef,
  useEffect,
  type DragEvent,
  type ChangeEvent,
  type RefObject,
} from "react";

interface UseKeyFileInputOptions {
  validate: (text: string) => boolean;
  onChange: (text: string) => void;
  onFileName?: (name: string) => void;
  disabled?: boolean;
  maxBytes?: number;
}

interface UseKeyFileInputReturn {
  fileInputRef: RefObject<HTMLInputElement | null>;
  dragging: boolean;
  inputMode: "file" | "text";
  setInputMode: (mode: "file" | "text") => void;
  fileSizeError: boolean;
  fileReadError: boolean;
  processFile: (file: File) => void;
  handleDrop: (e: DragEvent) => void;
  handleFileInputChange: (e: ChangeEvent<HTMLInputElement>) => void;
  setDragging: (v: boolean) => void;
}

/**
 * Wires a file input for picking a key: reads the file as text, validates it, and reports the
 * name. maxBytes stops a mis-picked file being read into memory — a private key is small, so
 * anything large is the wrong file.
 */
export function useKeyFileInput({
  validate,
  onChange,
  onFileName,
  disabled,
  maxBytes = 512 * 1024,
}: UseKeyFileInputOptions): UseKeyFileInputReturn {
  const [inputMode, setInputMode] = useState<"file" | "text">(
    disabled ? "text" : "file",
  );
  const [dragging, setDragging] = useState(false);
  const [fileSizeError, setFileSizeError] = useState(false);
  const [fileReadError, setFileReadError] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const onChangeRef = useRef(onChange);
  const validateRef = useRef(validate);
  const onFileNameRef = useRef(onFileName);

  useEffect(() => {
    onChangeRef.current = onChange;
    validateRef.current = validate;
    onFileNameRef.current = onFileName;
  }, [onChange, validate, onFileName]);

  const processFile = (file: File) => {
    if (file.size > maxBytes) {
      setFileSizeError(true);
      setFileReadError(false);
      return;
    }
    setFileSizeError(false);
    setFileReadError(false);
    const reader = new FileReader();
    reader.onload = () => {
      const text = reader.result as string;
      if (!validateRef.current(text.trim())) return;
      onChangeRef.current(text);
      if (onFileNameRef.current) {
        const base = file.name.replace(/\.[^.]+$/, "");
        onFileNameRef.current(base);
      }
    };
    reader.onerror = () => {
      setFileReadError(true);
    };
    reader.readAsText(file);
  };

  const handleDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    const file = e.dataTransfer?.files?.[0];
    if (file) processFile(file);
  };

  const handleFileInputChange = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (file) processFile(file);
    e.target.value = "";
  };

  useEffect(() => {
    if (disabled) return;
    const handlePaste = (e: ClipboardEvent) => {
      const active = document.activeElement;
      if (
        active instanceof HTMLInputElement ||
        active instanceof HTMLTextAreaElement
      )
        return;

      const text = e.clipboardData?.getData("text");
      if (text && validateRef.current(text.trim())) {
        e.preventDefault();
        onChangeRef.current(text);
      }
    };
    document.addEventListener("paste", handlePaste);
    return () => document.removeEventListener("paste", handlePaste);
  }, [disabled]);

  return {
    fileInputRef,
    dragging,
    fileSizeError,
    fileReadError,
    inputMode,
    setInputMode,
    processFile,
    handleDrop,
    handleFileInputChange,
    setDragging,
  };
}
