import {
  CheckCircleIcon,
  ArrowUpTrayIcon,
  ExclamationCircleIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useKeyFileInput } from "@/hooks/useKeyFileInput";
import { INPUT_MONO } from "@/utils/styles";
import FieldLabel from "@/components/common/fields/FieldLabel";
import FieldError from "@/components/common/fields/FieldError";
import FieldHint from "@/components/common/fields/FieldHint";
import { formatBytes } from "@/utils/bytes";

interface KeyFileInputProps {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  validate: (text: string) => boolean;
  onFileName?: (name: string) => void;
  disabled?: boolean;
  error?: string | null;
  accept?: string;
  placeholder?: string;
  rows?: number;
  hint?: string;
  disabledHint?: string;
  loadedLabel?: string;
  emptyLabel?: string;
  maxBytes?: number;
}

/**
 * A field that takes a key by paste or by file. The file is read in the browser and never
 * uploaded, which is the point — a private key must not reach the server.
 */
export default function KeyFileInput({
  id,
  label,
  value,
  onChange,
  validate,
  onFileName,
  disabled,
  error,
  accept,
  placeholder = "",
  rows = 3,
  hint,
  disabledHint,
  loadedLabel = "Key loaded",
  emptyLabel = "Drop key file, paste, or browse",
  maxBytes = 512 * 1024,
}: KeyFileInputProps) {
  const {
    fileInputRef,
    dragging,
    inputMode,
    setInputMode,
    fileSizeError,
    fileReadError,
    handleDrop,
    handleFileInputChange,
    setDragging,
  } = useKeyFileInput({ validate, onChange, onFileName, disabled, maxBytes });

  const errorId = `${id}-error`;
  const hintId = `${id}-hint`;
  const effectiveHint = disabled ? disabledHint : hint;
  const describedBy = error ? errorId : effectiveHint ? hintId : undefined;

  const renderErrorRow = (text: string) => (
    <span className="flex items-center gap-1">
      <ExclamationCircleIcon className="w-3.5 h-3.5 shrink-0" />
      {text}
    </span>
  );

  return (
    <div>
      <FieldLabel
        htmlFor={id}
        adornment={
          !disabled ? (
            <div className="flex gap-1 ml-auto">
              <button
                type="button"
                onClick={() => setInputMode("file")}
                className={cn(
                  "px-2 py-0.5 rounded text-2xs font-medium transition-all",
                  inputMode === "file"
                    ? "bg-primary/10 text-primary"
                    : "text-text-muted hover:text-text-secondary",
                )}
              >
                File
              </button>
              <button
                type="button"
                onClick={() => setInputMode("text")}
                className={cn(
                  "px-2 py-0.5 rounded text-2xs font-medium transition-all",
                  inputMode === "text"
                    ? "bg-primary/10 text-primary"
                    : "text-text-muted hover:text-text-secondary",
                )}
              >
                Text
              </button>
            </div>
          ) : undefined
        }
      >
        {label}
      </FieldLabel>

      {inputMode === "file" && !disabled ? (
        <div
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={handleDrop}
          className={cn(
            "flex flex-col items-center justify-center gap-2 px-4 py-6 border-2 border-dashed rounded-lg transition-all",
            dragging
              ? "border-primary bg-primary/5"
              : error
                ? "border-accent-red/30"
                : value
                  ? "border-accent-green/30 bg-accent-green/5"
                  : "border-border hover:border-primary/30",
          )}
        >
          <input
            ref={fileInputRef}
            type="file"
            accept={accept}
            className="hidden"
            onChange={handleFileInputChange}
          />
          {value ? (
            <>
              {error ? (
                <ExclamationCircleIcon className="w-5 h-5 text-accent-red" />
              ) : (
                <>
                  <CheckCircleIcon className="w-5 h-5 text-accent-green" />
                  <span className="text-xs text-accent-green font-medium">
                    {loadedLabel}
                  </span>
                </>
              )}
              <button
                type="button"
                onClick={() => onChange("")}
                className="text-2xs text-text-muted hover:text-text-primary transition-colors"
              >
                Clear
              </button>
            </>
          ) : (
            <button
              type="button"
              onClick={() => fileInputRef.current?.click()}
              className="flex flex-col items-center gap-2 cursor-pointer"
            >
              <ArrowUpTrayIcon className="w-5 h-5 text-text-muted" />
              <span className="text-xs text-text-secondary">{emptyLabel}</span>
            </button>
          )}
        </div>
      ) : (
        <textarea
          id={id}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={disabled ? "" : placeholder}
          rows={rows}
          disabled={disabled}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={cn(
            INPUT_MONO,
            "resize-none",
            disabled && "opacity-50 cursor-not-allowed",
          )}
        />
      )}

      {fileSizeError && (
        <FieldError id={`${id}-file-size-error`}>
          {renderErrorRow(`File is too large (max ${formatBytes(maxBytes)}).`)}
        </FieldError>
      )}
      {fileReadError && (
        <FieldError id={`${id}-file-read-error`}>
          {renderErrorRow("Failed to read file.")}
        </FieldError>
      )}
      {error ? (
        <FieldError id={errorId}>{renderErrorRow(error)}</FieldError>
      ) : (
        <FieldHint id={hintId}>{effectiveHint}</FieldHint>
      )}
    </div>
  );
}
