import DeviceLimitBanner from "@/components/common/DeviceLimitBanner";
import { features } from "@/edition";
import ConnectivityBanner from "../common/ConnectivityBanner";
import LicenseBanner from "../common/LicenseBanner";

/**
 * The instance-wide notices every signed-in shell shows across the top: lost connectivity and, on
 * an edition with an instance license, its expiry and its device limit.
 */
export default function LayoutBanners() {
  return (
    <>
      <ConnectivityBanner />
      {features().instanceLicense && (
        <>
          <LicenseBanner />
          <DeviceLimitBanner />
        </>
      )}
    </>
  );
}
