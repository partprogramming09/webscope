from typing import Optional
from pydantic import BaseModel


class BaseOrder(BaseModel):
    customer_id: int


class OrderIn(BaseOrder):
    notes: Optional[str] = None
    coupon: str | None = None
    priority: int = 1
