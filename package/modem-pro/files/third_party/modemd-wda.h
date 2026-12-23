/* Both USB dialers have the same WDA request layout. Match the data
 * format already selected by modemd on the mainline qmi_wwan device.
 * Keep the vendor encoder for mux sessions and Ethernet-mode links.
 */
#ifndef MODEMD_WDA_H
#define MODEMD_WDA_H

#include <stddef.h>
#include <stdio.h>
#include <string.h>

#ifndef MODEMD_NET_CLASS
#define MODEMD_NET_CLASS "/sys/class/net"
#endif

static USHORT modemd_wda_raw_ip(PQMUX_MSG msg, void *arg)
{
    PQMIWDS_ADMIN_SET_DATA_FORMAT_REQ_MSG fmt = &msg->SetDataFormatReq;
    (void)arg;
    fmt->QosDataFormatTlv.TLVType = 0x10;
    fmt->QosDataFormatTlv.TLVLength = cpu_to_le16(1);
    fmt->QosDataFormatTlv.QOSSetting = 0;
    fmt->UnderlyingLinkLayerProtocolTlv.TLVType = 0x11;
    fmt->UnderlyingLinkLayerProtocolTlv.TLVLength = cpu_to_le16(4);
    fmt->UnderlyingLinkLayerProtocolTlv.Value = cpu_to_le32(2); /* Raw IP */
    fmt->UplinkDataAggregationProtocolTlv.TLVType = 0x12;
    fmt->UplinkDataAggregationProtocolTlv.TLVLength = cpu_to_le16(4);
    fmt->UplinkDataAggregationProtocolTlv.Value = 0;
    fmt->DownlinkDataAggregationProtocolTlv.TLVType = 0x13;
    fmt->DownlinkDataAggregationProtocolTlv.TLVLength = cpu_to_le16(4);
    fmt->DownlinkDataAggregationProtocolTlv.Value = 0;
    return offsetof(QMIWDS_ADMIN_SET_DATA_FORMAT_REQ_MSG, DownlinkDataAggregationMaxDatagramsTlv);
}

static CUSTOMQMUX modemd_wda_format(const PROFILE_T *profile)
{
    const char *driver = profile->driver_name, *dev = profile->usbnet_adapter;
    char path[128];
    int mode;
    FILE *file;

    if (profile->qmap_mode || !dev || !driver || strcmp(driver, "qmi_wwan"))
        return WdaSetDataFormat;

    snprintf(path, sizeof(path), MODEMD_NET_CLASS "/%s/qmi/raw_ip", dev);
    file = fopen(path, "r");
    if (!file)
        return WdaSetDataFormat;
    mode = fgetc(file);
    fclose(file);
    return mode == 'Y' ? modemd_wda_raw_ip : WdaSetDataFormat;
}

#endif
