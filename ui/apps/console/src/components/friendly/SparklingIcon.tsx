import { SparklesIcon } from "@heroicons/react/24/solid";

/**
 * The golden AI mark with sparks coming off it, decorative. The sparks stay still for whoever asked
 * the system for less motion.
 */
export default function SparklingIcon() {
  return (
    <span aria-hidden="true" className="friendly-sparks">
      <SparklesIcon className="h-5 w-5" />
      <i />
      <i />
      <i />
      <i />
      <i />
    </span>
  );
}
