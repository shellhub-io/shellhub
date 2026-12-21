import QRCode from "qrcode";
import { useEffect, useRef } from "react";

interface QRCodeDisplayProps {
  otpauthUrl: string;
  size?: number;
}

/**
 * Renders an MFA secret as a QR code on a canvas. Drawn in the browser, so the secret is never
 * sent anywhere to be turned into an image.
 */
export function QRCodeDisplay({ otpauthUrl, size = 200 }: QRCodeDisplayProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    if (canvasRef.current && otpauthUrl) {
      QRCode.toCanvas(
        canvasRef.current,
        otpauthUrl,
        { width: size },
        (error) => {
          if (error) {
            console.error("Error generating QR code:", error);
          }
        },
      );
    }
  }, [otpauthUrl, size]);

  return (
    <canvas
      ref={canvasRef}
      // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- the code is drawn on a canvas, which an <img> cannot be
      role="img"
      aria-label="MFA QR code"
      className="mx-auto rounded-lg"
    />
  );
}
