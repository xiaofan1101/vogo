package system

// These hooks exist only in the system test binary. They let external-package
// lifecycle tests exercise the attachment worker alongside the recycle service.
var (
	TestEncodeAttachmentObjectLocator                     = encodeAttachmentObjectLocator
	TestDeleteAttachmentObjectByLocatorOutsideTransaction = deleteAttachmentObjectByLocatorOutsideTransaction
	TestFinalizeAttachmentPurgeTx                         = finalizeAttachmentPurgeTx
	TestClaimAttachmentDeleteQueueItem                    = Attachment().claimAttachmentDeleteQueueItem
	TestFinishAttachmentDeleteQueueItem                   = Attachment().finishAttachmentDeleteQueueItem
)

const TestAttachmentQueueStatusProcessing = attachmentQueueStatusProcessing
