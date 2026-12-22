import { fireEvent } from "@testing-library/react";

/**
 * Drops a text file on target, the way a user drags one in from the desktop. It returns before the
 * component has read the file, so wait for what the read renders before asserting.
 */
export function dropFile(target: Element, name: string, content: string) {
  fireEvent.drop(target, {
    dataTransfer: {
      files: [new File([content], name, { type: "text/plain" })],
    },
  });
}
