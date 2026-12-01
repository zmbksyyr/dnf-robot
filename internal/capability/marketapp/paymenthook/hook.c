/* Game ELF da417c5e...: cdecl i386, original billing connection and mutex.
 * Entries are installed only at the documented auction call sites. */
typedef unsigned long long u64;
typedef _Bool boolean;
typedef struct { unsigned type; u64 id __attribute__((packed)); } Bill;
typedef struct { unsigned price; u64 auction __attribute__((packed)); unsigned fee; Bill purchase, commission; } Info;
typedef struct { u64 auction; unsigned price, unused; Bill purchase, commission; } PrePay;
_Static_assert(sizeof(Bill)==12 && sizeof(Info)==40, "game billing layout");
_Static_assert(sizeof(PrePay)==40, "game pending payment layout");

#define FN(address, result, ...) ((result (*)(__VA_ARGS__))(address))
#define ENTRY __attribute__((force_align_arg_pointer, visibility("hidden")))

static void *billing_cash(void) {
    void *helper=*(void **)0x0941f734;
    void *manager=(*(void *(**)(void *))(*(char **)helper+0x3c))(helper);
    return FN(0x0817a2ee, void *, void *)(manager);
}

static int payment(void *cash, u64 purchase, u64 fee, int operation, u64 auction, unsigned buyer) {
    void *guard;
    char *db=(char *)cash+8;
    int error=16;
    FN(0x0810544c, void, void *, void *)(&guard,(char *)cash+0x42094);
    boolean ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,"SET @robot_auction_error=16");
    if (ok) ok=FN(0x083f4326, boolean, void *, boolean)(db,1);
    if (ok) {
        if (operation==2)
            ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,
                "CALL taiwan_billing.robot_auction_hold_v3(%llu,%llu,%llu,%u,@robot_auction_error)",purchase,fee,auction,buyer);
        else
            ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,
                "CALL taiwan_billing.robot_auction_finish_v1(%llu,%d,@robot_auction_error)",purchase,operation);
    }
    if (ok) ok=FN(0x083f4326, boolean, void *, boolean)(db,1);
    if (ok) ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,"SELECT @robot_auction_error");
    if (ok) ok=FN(0x083f4326, boolean, void *, boolean)(db,1);
    if (ok) ok=FN(0x083f44bc, boolean, void *)(db);
    if (ok) ok=FN(0x0811692c, boolean, void *, int, int *)(db,0,&error);
    FN(0x08105468, void, void *)(&guard);
    return ok ? error : 16;
}

ENTRY int confirm_hook(void *cash, const Bill *bill) {
    return payment(cash,bill->id,0,1,0,0);
}

ENTRY int cancel_hook(void *cash, const Bill *bill) {
    return bill->id ? payment(cash,bill->id,0,0,0,0) : 0;
}

ENTRY boolean buy_hook(void *vending, void *user, Info *info, int amount, boolean vip, int rate) {
    info->purchase=(Bill){0};
    info->commission=(Bill){0};
    boolean bought=FN(0x08175c5c, boolean, void *, void *, Info *, int, boolean, int)(vending,user,info,amount,vip,rate);
    void *cash=billing_cash();
    if (bought && payment(cash,info->purchase.id,info->commission.id,2,info->auction,
        FN(0x080cbc4e, unsigned, void *)(user))==0) return 1;
    /* No point request was sent, so cancelling a possibly committed hold is safe.
     * A partial original purchase is cancelled through the same SQL fallback. */
    cancel_hook(cash,&info->purchase);
    cancel_hook(cash,&info->commission);
    return 0;
}

/* Called in the original market-search and next-purchase dispatchers.
 * SQL recovery settles money off-thread; CUser and PrePayInfo stay on the
 * game's request thread. An unresolved hold continues to block purchases. */
ENTRY unsigned pending_hook(void *user) {
    unsigned buyer=FN(0x080cbc4e, unsigned, void *)(user);
    void *manager=FN(0x08231f20, void *, void)();
    PrePay *info=FN(0x082151b8, PrePay *, void *, unsigned)(manager,buyer);
    if (info) {
        void *guard;
        void *cash=billing_cash();
        char *db=(char *)cash+8;
        int settled=0;
        FN(0x0810544c, void, void *, void *)(&guard,(char *)cash+0x42094);
        boolean ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,
            "SELECT CASE WHEN p.state='confirmed' AND q.buyer_postal_id>q.mail_floor THEN 1 "
            "WHEN p.state='canceled' AND q.buyer_postal_id=0 AND r.purchase_tran IS NOT NULL "
            "THEN 256+r.reason ELSE 0 END FROM taiwan_billing.robot_auction_payment p "
            "JOIN taiwan_billing.robot_auction_request q USING(purchase_tran) "
            "LEFT JOIN taiwan_billing.robot_auction_rejection r ON r.purchase_tran=p.purchase_tran "
            "AND r.auction_id=q.auction_id AND r.buyer_id=q.buyer_id AND r.amount=p.amount "
            "WHERE p.purchase_tran=%llu AND p.fee_tran=%llu "
            "AND q.auction_id=%llu AND q.buyer_id=%u AND p.amount=%u "
            ,info->purchase.id,info->commission.id,info->auction,buyer,info->price);
        if (ok) ok=FN(0x083f4326, boolean, void *, boolean)(db,1);
        if (ok) ok=FN(0x083f44bc, boolean, void *)(db);
        if (ok) ok=FN(0x0811692c, boolean, void *, int, int *)(db,0,&settled);
        FN(0x08105468, void, void *)(&guard);
        if (ok && settled>=256 && settled<=511) {
            /* Replay the durable rejection through the original handler. Its
             * cancellation is idempotent and it sends the original failure
             * layout/reason, clears buying, deletes PrePay, and refreshes cash. */
            char reply[66]={0};
            *(unsigned *)reply=1;
            *(unsigned *)(reply+4)=buyer;
            *(unsigned *)(reply+8)=info->price;
            reply[13]=(unsigned char)(settled-256);
            *(u64 *)(reply+14)=info->auction;
            *(u64 *)(reply+58)=info->purchase.id;
            FN(0x084d6cda, int, void *, void *, char *, int)(0,user,reply,sizeof(reply));
        }
        if (ok && settled==1) {
            FN(0x08692a08, void, void *, boolean)(user,0);
            FN(0x084ed10e, void, void *, unsigned)(manager,buyer);
            /* The client also waits for command 188. Notify the confirmed
             * delivery using the original result packet layout and APIs:
             * header(1,188), success=1, pay_type=1. No new billing or mail. */
            unsigned packet[8];
            FN(0x0858dd4c, void, void *)(packet);
            FN(0x080cb8fc, void, void *, int, int)(packet,1,188);
            FN(0x080cb920, void, void *, int)(packet,1);
            FN(0x080cb920, void, void *, int)(packet,1);
            FN(0x080cb958, void, void *, boolean)(packet,1);
            FN(0x086485ba, void, void *, void *)(user,packet);
            FN(0x0858de80, void, void *)(packet);
            void *helper=*(void **)0x0941f734;
            (*(void (**)(void *, void *))(*(char **)helper+0x2c))(helper,user);
        }
    }
    return buyer;
}

/* Echoed purchase IDs distinguish even repeated buys of the same listing. */
ENTRY int result_hook(void *self, void *user, char *data, int length) {
    if (length>=22 && *(unsigned *)data==1) {
        unsigned buyer=FN(0x080cbc4e, unsigned, void *)(user);
        void *manager=FN(0x08231f20, void *, void)();
        PrePay *info=FN(0x082151b8, PrePay *, void *, unsigned)(manager,buyer);
        if (!info || length!=66 || info->purchase.id!=*(u64 *)(data+58) ||
            info->auction!=*(u64 *)(data+14) || info->price!=*(unsigned *)(data+8)) return 0;
    }
    return FN(0x084d6cda, int, void *, void *, char *, int)(self,user,data,length);
}

/* Extend only the GP purchase at Inter_OwnerisVIP+0x1d8. The original 51-byte
 * request stays intact; SendPacket copies this 59-byte stack buffer. */
ENTRY int request_hook(void *proxy, char *packet) {
    unsigned buyer=*(unsigned *)(packet+0x16);
    void *manager=FN(0x08231f20, void *, void)();
    PrePay *info=FN(0x082151b8, PrePay *, void *, unsigned)(manager,buyer);
    if (!info) return 0;
    char request[59];
    for (unsigned i=0;i<51;i++) request[i]=packet[i];
    *(unsigned *)(request+2)=sizeof(request);
    *(u64 *)(request+51)=info->purchase.id;
    return FN(0x082f7c2c, int, void *, char *)(proxy,request);
}

/* dispatchPointPacket rebuilds a fixed 58-byte internal signal. Append the
 * echoed ID after that rebuild, before the original queue takes ownership.
 * At this one call site the incoming packet is at guard+0x60. */
ENTRY int result_queue_hook(void *queue, int index, char *guard) {
    char *packet=*(char **)(guard+0x60);
    if (*(unsigned *)(packet+2)==84)
        FN(0x080de652, void, void *, void *, int)(guard,packet+76,8);
    return FN(0x08570fde, int, void *, int, void *)(queue,index,guard);
}

#define REJECTION_QUEUE_OWNER (-0x524f42)

/* onAUCTION_BIDDING_GP serializer at 080784a5. Its local reply is EBP-0xb2;
 * the original request pointer is EBP-0x2c, hence packet+0x86. Both layouts
 * and this call site are guarded by the point ELF hash and original bytes.
 * Queue receipts through point's own DB thread, never its network connection. */
ENTRY void *point_result_hook(void *cell, char *packet) {
    char *request=*(char **)(packet+0x86);
    if (*(unsigned *)(request+2)!=59)
        return FN(0x0807293e, void *, void *, char *)(cell,packet);
    u64 purchase=*(u64 *)(request+51);
    char reply[84];
    for (unsigned i=0;i<76;i++) reply[i]=packet[i];
    *(unsigned *)(reply+2)=sizeof(reply);
    *(u64 *)(reply+76)=purchase;
    if (purchase && !packet[30] && *(u64 *)(packet+32)==*(u64 *)(request+43) &&
        *(unsigned *)(packet+26)==*(unsigned *)(request+39)) {
        char *auction=FN(0x080568a4, char *, void)();
        FN(0x08055328, void, void *, u64, int, unsigned, int, unsigned)(auction+0x54,
            purchase,REJECTION_QUEUE_OWNER,*(unsigned *)(request+22),
            (unsigned char)packet[31],*(unsigned *)(request+39));
    }
    return FN(0x0807293e, void *, void *, char *)(cell,reply);
}

/* Only our marked buyer-history transactions become rejection receipts.
 * Ordinary history retains the original query and arguments. */
ENTRY boolean rejection_query_hook(void *db, const char *format, int month,
    u64 identity, int when, int owner, unsigned buyer, int event, unsigned price, unsigned reserved) {
    if (owner!=REJECTION_QUEUE_OWNER)
        return FN(0x080a1fba, boolean, void *, const char *, ...)(db,format,
            month,identity,when,owner,buyer,event,price,reserved);
    return FN(0x080a1fba, boolean, void *, const char *, ...)(db,
        "INSERT IGNORE INTO taiwan_billing.robot_auction_rejection "
        "(purchase_tran,auction_id,buyer_id,amount,reason,created_at) "
        "SELECT p.purchase_tran,q.auction_id,q.buyer_id,p.amount,%d,NOW() "
        "FROM taiwan_billing.robot_auction_payment p "
        "JOIN taiwan_billing.robot_auction_request q USING(purchase_tran) "
        "WHERE p.purchase_tran=%llu AND q.buyer_id=%u AND p.amount=%u "
        "AND p.state<>'confirmed' AND q.buyer_postal_id=0",event,identity,buyer,price);
}

/* Point ELF 0339aa6c...: only the buyer insert in SEND_PACKAGE_BY_EXPIRE.
 * Its parent DB transaction carries auction_id at +0x2c; the buyer package
 * begins at +0x17b. The original function returns zero after writing postal. */
ENTRY int delivery_hook(void *handler, void *db, char *package, unsigned *postal, int type) {
    int result=FN(0x08071230, int, void *, void *, char *, unsigned *, int)(handler,db,package,postal,type);
    if (result==0 && *postal) {
        u64 auction=*(u64 *)(package-0x17b+0x2c);
        boolean ok=FN(0x080a1fba, boolean, void *, const char *, ...)(db,
            "UPDATE taiwan_billing.robot_auction_request q "
            "JOIN taiwan_billing.robot_auction_payment p USING(purchase_tran) "
            "JOIN taiwan_cain_2nd.postal m ON m.postal_id=%u "
            "LEFT JOIN taiwan_billing.robot_auction_request newer "
            "ON newer.auction_id=q.auction_id AND newer.buyer_id=q.buyer_id AND newer.purchase_tran>q.purchase_tran "
            "SET q.buyer_postal_id=m.postal_id "
            "WHERE q.auction_id=%llu AND newer.purchase_tran IS NULL AND p.state='held' "
            "AND q.buyer_postal_id=0 AND m.postal_id>q.mail_floor "
            "AND m.receive_charac_no=q.buyer_id AND m.send_charac_no=q.owner_id "
            "AND m.item_id=q.item_id AND m.add_info=q.quantity AND m.type=4",*postal,auction);
        if (ok) FN(0x080a2016, int, void *, boolean)(db,1);
    }
    return result;
}
